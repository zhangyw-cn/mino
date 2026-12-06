package integration_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
	"github.com/zhangyw-cn/mino/internal/server"
	"github.com/zhangyw-cn/mino/internal/watcher"
)

// startStack wires a catalog, watcher, hub, and HTTP server over a temp root
// holding a.html and doc.md, mirroring how mino runs.
func startStack(t *testing.T) (root string, cat *catalog.Catalog, ts *httptest.Server) {
	t.Helper()

	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("v1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte("# doc"), 0o644); err != nil {
		t.Fatal(err)
	}

	matcher, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat = catalog.New(root, matcher)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	pre.Warm()
	t.Cleanup(pre.Close)

	hub := server.NewHub()
	srv := server.New(root, "e2e", "", cat, hub, pre)
	w, err := watcher.Start(root, cat, func(events []catalog.Event) {
		for _, event := range events {
			hub.Publish(event)
		}
		pre.HandleEvents(events)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Errorf("close watcher: %v", err)
		}
	})
	srv.SetWatchEnabled(true)

	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return root, cat, ts
}

// startFulltextStack is startStack plus a full-text service fed by the watcher.
func startFulltextStack(t *testing.T) (root string, ts *httptest.Server) {
	t.Helper()

	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "page.html"),
		[]byte(`<h1>中文标题</h1><p>全文搜索支持预先扫描建立索引。</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "doc.md"),
		[]byte("# 文档\n\n这是 Markdown 里的句子。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	matcher, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, matcher)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	pre.Warm()
	t.Cleanup(pre.Close)

	ft := fulltext.NewService(root, cat, pre)
	t.Cleanup(ft.Close)
	ft.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})

	hub := server.NewHub()
	srv := server.New(root, "e2e-fulltext", "", cat, hub, pre)
	srv.SetFulltext(ft)
	w, err := watcher.Start(root, cat, func(events []catalog.Event) {
		for _, event := range events {
			hub.Publish(event)
		}
		pre.HandleEvents(events)
		ft.HandleEvents(events)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Errorf("close watcher: %v", err)
		}
	})
	srv.SetWatchEnabled(true)

	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return root, ts
}

// fulltextResults returns the paths /api/fulltext reports for q.
func fulltextResults(t *testing.T, url string) []string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Enabled bool `json:"enabled"`
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.Enabled {
		t.Fatal("fulltext disabled")
	}
	out := make([]string, 0, len(body.Results))
	for _, item := range body.Results {
		out = append(out, item.Path)
	}
	return out
}

func TestE2EFulltextSearch(t *testing.T) {
	root, ts := startFulltextStack(t)

	deadline := time.Now().Add(5 * time.Second)
	for {
		got := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("全文搜索"))
		hit := slices.Contains(got, "page.html")
		sawMarkdown := len(fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("Markdown"))) > 0
		if hit && sawMarkdown {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index never returned page.html; last = %v", got)
		}
		time.Sleep(25 * time.Millisecond)
	}

	if err := os.WriteFile(filepath.Join(root, "page.html"),
		[]byte(`<h1>改过了</h1><p>新的正文替换旧内容。</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		old := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("全文搜索"))
		fresh := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("新的正文"))
		if !slices.Contains(old, "page.html") && slices.Contains(fresh, "page.html") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index did not follow the edit; old=%v fresh=%v", old, fresh)
		}
		time.Sleep(25 * time.Millisecond)
	}

	if err := os.WriteFile(filepath.Join(root, "doc.md"), []byte("# 文档\n\n改写后的句子甲甲甲。\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		fresh := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("甲甲甲"))
		old := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("Markdown"))
		if slices.Contains(fresh, "doc.md") && !slices.Contains(old, "doc.md") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("markdown edit did not reach the index; fresh=%v old=%v", fresh, old)
		}
		time.Sleep(25 * time.Millisecond)
	}

	if err := os.Remove(filepath.Join(root, "page.html")); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		got := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("新的正文"))
		if !slices.Contains(got, "page.html") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("removed page.html is still searchable: %v", got)
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestE2ELiveUpdate(t *testing.T) {
	root, cat, ts := startStack(t)

	assertTreeContains(t, ts.URL+"/api/tree", "a.html", "doc.md")
	assertBody(t, ts.URL+"/api/raw/doc.md", "# doc")
	assertBodyContains(t, ts.URL+"/apps/doc.md", `data-path="doc.md"`)

	var search struct {
		Results []string `json:"results"`
	}
	getJSON(t, ts.URL+"/api/search?q=a.html", &search)
	if !slices.Contains(search.Results, "a.html") {
		t.Fatalf("search results = %v, want a.html", search.Results)
	}

	if err := os.WriteFile(filepath.Join(root, "b.html"), []byte("b"), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for !cat.Has("b.html") && time.Now().Before(deadline) {
		time.Sleep(25 * time.Millisecond)
	}
	if !cat.Has("b.html") {
		t.Fatal("watcher did not add b.html to catalog")
	}

	assertTreeContains(t, ts.URL+"/api/tree", "a.html", "b.html", "doc.md")

	assertBody(t, ts.URL+"/apps/a.html", "v1")
	assertBody(t, ts.URL+"/apps/b.html", "b")
	assertBody(t, ts.URL+"/api/raw/doc.md", "# doc")
	assertBodyContains(t, ts.URL+"/apps/doc.md", `data-path="doc.md"`)
}

func TestE2ESSEAnnouncesNewMarkdown(t *testing.T) {
	root, _, ts := startStack(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/events: status = %d", res.StatusCode)
	}

	lines := make(chan string)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
	}()

	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("# note"), 0o644); err != nil {
		t.Fatal(err)
	}

	timeout := time.After(10 * time.Second)
	var sawAdded bool
	var payload string
	for !sawAdded || payload == "" {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("event stream closed before added event")
			}
			switch {
			case line == "event: added":
				sawAdded = true
			case sawAdded && strings.HasPrefix(line, "data: "):
				payload = strings.TrimPrefix(line, "data: ")
			}
		case <-timeout:
			t.Fatal("timed out waiting for md added event")
		}
	}

	var event struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event data %q: %v", payload, err)
	}
	if event.Path != "note.md" {
		t.Fatalf("event path = %q, want note.md", event.Path)
	}
}

func TestE2ESSEAnnouncesNewFile(t *testing.T) {
	root, _, ts := startStack(t)

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/events: status = %d, want %d", res.StatusCode, http.StatusOK)
	}
	if contentType := res.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("content type = %q, want text/event-stream", contentType)
	}

	lines := make(chan string)
	readErrs := make(chan error, 1)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
		if err := scanner.Err(); err != nil {
			readErrs <- err
		}
	}()

	// The stream is live once headers arrive, so events for later writes are seen.
	if err := os.WriteFile(filepath.Join(root, "c.html"), []byte("c"), 0o644); err != nil {
		t.Fatal(err)
	}

	timeout := time.After(10 * time.Second)
	var sawAdded bool
	var payload string
	for !sawAdded || payload == "" {
		select {
		case line, ok := <-lines:
			if !ok {
				t.Fatal("event stream closed before added event")
			}
			switch {
			case line == "event: added":
				sawAdded = true
			case sawAdded && strings.HasPrefix(line, "data: "):
				payload = strings.TrimPrefix(line, "data: ")
			}
		case err := <-readErrs:
			t.Fatalf("read event stream: %v", err)
		case <-timeout:
			t.Fatal("timed out waiting for added event on /api/events")
		}
	}

	var event struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal([]byte(payload), &event); err != nil {
		t.Fatalf("decode event data %q: %v", payload, err)
	}
	if event.Path != "c.html" {
		t.Fatalf("event path = %q, want c.html", event.Path)
	}
}

func TestE2ECompanionAssetsAndSSE(t *testing.T) {
	root, cat, ts := startStack(t)

	if err := os.MkdirAll(filepath.Join(root, "tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "tools", "app.css"), []byte("body{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "pic.svg"), []byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`), 0o644); err != nil {
		t.Fatal(err)
	}

	assertBody(t, ts.URL+"/apps/tools/app.css", "body{}")
	assertBodyContains(t, ts.URL+"/apps/pic.svg", "<svg")
	if cat.Has("tools/app.css") || cat.Has("pic.svg") {
		t.Fatal("assets must not enter the catalog")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept", "text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/events: status = %d", res.StatusCode)
	}
	if contentType := res.Header.Get("Content-Type"); !strings.HasPrefix(contentType, "text/event-stream") {
		t.Fatalf("content type = %q, want text/event-stream", contentType)
	}

	lines := make(chan string)
	readErrs := make(chan error, 1)
	go func() {
		defer close(lines)
		scanner := bufio.NewScanner(res.Body)
		for scanner.Scan() {
			select {
			case lines <- scanner.Text():
			case <-ctx.Done():
				return
			}
		}
		if err := scanner.Err(); err != nil {
			readErrs <- err
		}
	}()

	waitAssetEvent := func(kind, wantPath string) {
		t.Helper()
		timeout := time.After(10 * time.Second)
		var saw bool
		var payload string
		for !saw || payload == "" {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("event stream closed before %s", kind)
				}
				switch {
				case line == "event: "+kind:
					saw = true
				case saw && strings.HasPrefix(line, "data: "):
					payload = strings.TrimPrefix(line, "data: ")
				}
			case err := <-readErrs:
				t.Fatalf("read event stream: %v", err)
			case <-timeout:
				t.Fatalf("timed out waiting for %s", kind)
			}
		}
		var event struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			t.Fatalf("decode event data %q: %v", payload, err)
		}
		if event.Path != wantPath {
			t.Fatalf("path = %q, want %s", event.Path, wantPath)
		}
	}

	if err := os.WriteFile(filepath.Join(root, "tools", "app.css"), []byte("body{color:red}"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitAssetEvent("asset-changed", "tools/app.css")

	if err := os.Remove(filepath.Join(root, "tools", "app.css")); err != nil {
		t.Fatal(err)
	}
	waitAssetEvent("asset-removed", "tools/app.css")
}

func assertTreeContains(t *testing.T, url string, wantFiles ...string) {
	t.Helper()
	var tree struct {
		Name     string `json:"name"`
		Path     string `json:"path"`
		Type     string `json:"type"`
		Children []struct {
			Name string `json:"name"`
			Type string `json:"type"`
		} `json:"children"`
	}
	getJSON(t, url, &tree)
	if tree.Name != "." || tree.Path != "" || tree.Type != "dir" {
		t.Fatalf("tree root = %+v, want dir at .", tree)
	}
	names := make([]string, len(tree.Children))
	for i, child := range tree.Children {
		names[i] = child.Name
	}
	for _, want := range wantFiles {
		if !slices.Contains(names, want) {
			t.Fatalf("tree children = %v, want %q", names, want)
		}
	}
}

func getJSON(t *testing.T, url string, target any) {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d", url, response.StatusCode, http.StatusOK)
	}
	if err := json.NewDecoder(response.Body).Decode(target); err != nil {
		t.Fatal(err)
	}
}

func assertBody(t *testing.T, url, want string) {
	t.Helper()
	body := getOKBody(t, url)
	if string(body) != want {
		t.Fatalf("GET %s: body = %q, want %q", url, body, want)
	}
}

func assertBodyContains(t *testing.T, url, want string) {
	t.Helper()
	body := getOKBody(t, url)
	if !strings.Contains(string(body), want) {
		preview := string(body)
		if len(preview) > 240 {
			preview = preview[:240] + "…"
		}
		t.Fatalf("GET %s: body preview = %q, want substring %q", url, preview, want)
	}
}

func getOKBody(t *testing.T, url string) []byte {
	t.Helper()
	response, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: status = %d, want %d; body = %q", url, response.StatusCode, http.StatusOK, body)
	}
	return body
}
