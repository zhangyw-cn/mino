package prerender_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

func newTestService(t *testing.T) (root string, cat *catalog.Catalog, svc *prerender.Service) {
	t.Helper()
	root = t.TempDir()
	writeFile(t, root, "docs/sample.md", "# Title\n")
	writeFile(t, root, "docs/page.html", "<html>raw</html>")
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat = catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	reg := prerender.NewRegistry(prerender.NewMarkdownRenderer())
	svc = prerender.NewService(root, cat, reg, 0)
	t.Cleanup(svc.Close)
	return root, cat, svc
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func TestServiceHTMLBeforeWarmRendersSync(t *testing.T) {
	_, _, svc := newTestService(t)
	html, err := svc.HTML("docs/sample.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, "<h1") {
		t.Fatalf("html = %q, want <h1", html)
	}
}

func TestServiceWarmAndHTML(t *testing.T) {
	root, cat, svc := newTestService(t)
	svc.Warm()

	cache := prerender.NewCache(root)
	if _, _, ok, err := cache.Load("docs/sample.md"); err != nil || !ok {
		t.Fatalf("Load after Warm ok=%v err=%v", ok, err)
	}
	if _, _, ok, _ := cache.Load("docs/page.html"); ok {
		t.Fatal("HTML source must not be cached")
	}

	html, err := svc.HTML("docs/sample.md")
	if err != nil || !strings.Contains(html, "<h1") {
		t.Fatalf("HTML = %q, %v", html, err)
	}

	// Changed source is re-rendered asynchronously.
	writeFile(t, root, "docs/sample.md", "# Changed Heading Longer\n")
	svc.HandleEvents(cat.ApplyFSChange(filepath.Join(root, "docs", "sample.md"), false))
	eventually(t, "async rebuild", func() bool {
		_, meta, ok, _ := cache.Load("docs/sample.md")
		return ok && meta.SourceSize == int64(len("# Changed Heading Longer\n"))
	})
	html, err = svc.HTML("docs/sample.md")
	if err != nil || !strings.Contains(html, "Changed Heading Longer") {
		t.Fatalf("HTML after change = %q, %v", html, err)
	}

	// Removed source drops cache and yields ErrNotFound.
	if err := os.Remove(filepath.Join(root, "docs", "sample.md")); err != nil {
		t.Fatal(err)
	}
	svc.HandleEvents(cat.ApplyFSChange(filepath.Join(root, "docs", "sample.md"), true))
	eventually(t, "cache removed", func() bool {
		_, _, ok, _ := cache.Load("docs/sample.md")
		return !ok
	})
	if _, err := svc.HTML("docs/sample.md"); !errors.Is(err, prerender.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestServiceHTMLNotFound(t *testing.T) {
	_, _, svc := newTestService(t)
	for _, rel := range []string{"missing.md", "docs/page.html", "../etc/passwd", "/abs.md"} {
		if _, err := svc.HTML(rel); !errors.Is(err, prerender.ErrNotFound) {
			t.Errorf("HTML(%q) err = %v, want ErrNotFound", rel, err)
		}
	}
}

func TestServiceHTMLNormalizesPath(t *testing.T) {
	_, _, svc := newTestService(t)
	html, err := svc.HTML("docs/../docs/./sample.md")
	if err != nil || !strings.Contains(html, "<h1") {
		t.Fatalf("HTML = %q, %v", html, err)
	}
}

func TestServiceHTMLRerendersOnRendererMismatch(t *testing.T) {
	root, _, svc := newTestService(t)
	cache := prerender.NewCache(root)
	src, _ := os.ReadFile(filepath.Join(root, "docs", "sample.md"))
	info, _ := os.Stat(filepath.Join(root, "docs", "sample.md"))
	if err := cache.Store("docs/sample.md", "old-renderer", info, src, "<p>stale</p>"); err != nil {
		t.Fatal(err)
	}
	html, err := svc.HTML("docs/sample.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "stale") || !strings.Contains(html, "<h1") {
		t.Fatalf("html = %q, want re-render", html)
	}
	_, meta, ok, _ := cache.Load("docs/sample.md")
	if !ok || meta.Renderer != "markdown-gfm-v3" {
		t.Fatalf("meta = %+v ok=%v", meta, ok)
	}
}

func TestServiceHTMLServesFreshCache(t *testing.T) {
	root, _, svc := newTestService(t)
	cache := prerender.NewCache(root)
	src, _ := os.ReadFile(filepath.Join(root, "docs", "sample.md"))
	info, _ := os.Stat(filepath.Join(root, "docs", "sample.md"))
	if err := cache.Store("docs/sample.md", "markdown-gfm-v3", info, src, "<p>from-cache</p>"); err != nil {
		t.Fatal(err)
	}
	html, err := svc.HTML("docs/sample.md")
	if err != nil || html != "<p>from-cache</p>" {
		t.Fatalf("html = %q, %v", html, err)
	}
}

// stubRenderer is a controllable Renderer for .md files.
type stubRenderer struct {
	fail    atomic.Bool
	calls   atomic.Int32
	started chan struct{} // if non-nil, receives once per Render entry
	gate    chan struct{} // if non-nil, Render blocks until closed
	mu      sync.Mutex
	srcs    []string
}

func (r *stubRenderer) ID() string                { return "stub-v1" }
func (r *stubRenderer) CanHandle(rel string) bool { return strings.HasSuffix(rel, ".md") }
func (r *stubRenderer) Render(src []byte) (string, error) {
	r.calls.Add(1)
	r.mu.Lock()
	r.srcs = append(r.srcs, string(src))
	r.mu.Unlock()
	if r.started != nil {
		r.started <- struct{}{}
	}
	if r.gate != nil {
		<-r.gate
	}
	if r.fail.Load() {
		return "", errors.New("boom")
	}
	return "<p>" + string(src) + "</p>", nil
}

func newStubService(t *testing.T, r prerender.Renderer) (string, *catalog.Catalog, *prerender.Service) {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "docs/sample.md", "v1")
	writeFile(t, root, "docs/page.html", "<html>raw</html>")
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	svc := prerender.NewService(root, cat, prerender.NewRegistry(r), 0)
	t.Cleanup(svc.Close)
	return root, cat, svc
}

func TestServiceAsyncRebuildFailureKeepsPreviousCache(t *testing.T) {
	r := &stubRenderer{}
	root, cat, svc := newStubService(t, r)
	svc.Warm()
	cache := prerender.NewCache(root)
	html, meta, ok, err := cache.Load("docs/sample.md")
	if err != nil || !ok || html != "<p>v1</p>" {
		t.Fatalf("after Warm html=%q ok=%v err=%v", html, ok, err)
	}

	r.fail.Store(true)
	before := r.calls.Load()
	writeFile(t, root, "docs/sample.md", "version-two")
	svc.HandleEvents(cat.ApplyFSChange(filepath.Join(root, "docs", "sample.md"), false))
	eventually(t, "failing rebuild attempt", func() bool { return r.calls.Load() > before })
	svc.Close() // waits for the in-flight rebuild to finish

	html2, meta2, ok, err := cache.Load("docs/sample.md")
	if err != nil || !ok {
		t.Fatalf("cache lost after failed rebuild ok=%v err=%v", ok, err)
	}
	if html2 != "<p>v1</p>" || meta2.SourceSHA256 != meta.SourceSHA256 || meta2.SourceSize != meta.SourceSize {
		t.Fatalf("cache changed after failed rebuild: html=%q meta=%+v (was %+v)", html2, meta2, meta)
	}
}

func TestServiceHandleEventsIgnoresHTML(t *testing.T) {
	r := &stubRenderer{}
	root, _, svc := newStubService(t, r)
	svc.HandleEvents([]catalog.Event{
		{Kind: catalog.EventChanged, Path: "docs/page.html"},
		{Kind: catalog.EventAdded, Path: "docs/page.html"},
		{Kind: catalog.EventChanged, Path: "docs/sample.md"}, // sentinel, processed after
	})
	eventually(t, "sentinel render", func() bool { return r.calls.Load() >= 1 })
	svc.Close()

	r.mu.Lock()
	srcs := append([]string(nil), r.srcs...)
	r.mu.Unlock()
	if len(srcs) != 1 || srcs[0] != "v1" {
		t.Fatalf("renderer saw %q, want only the .md sentinel", srcs)
	}
	if _, _, ok, _ := prerender.NewCache(root).Load("docs/page.html"); ok {
		t.Fatal("HTML-only event must not create cache")
	}
}

func TestServiceRemovedDuringInFlightRebuildLeavesNoOrphan(t *testing.T) {
	r := &stubRenderer{started: make(chan struct{}, 4), gate: make(chan struct{})}
	root, cat, svc := newStubService(t, r)
	cache := prerender.NewCache(root)
	abs := filepath.Join(root, "docs", "sample.md")

	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "docs/sample.md"}})
	select {
	case <-r.started:
	case <-time.After(3 * time.Second):
		t.Fatal("rebuild did not start")
	}

	// File disappears while the worker is mid-render.
	if err := os.Remove(abs); err != nil {
		t.Fatal(err)
	}
	evs := cat.ApplyFSChange(abs, true)
	svc.HandleEvents(evs)
	time.Sleep(50 * time.Millisecond) // removal must queue behind the in-flight rebuild
	close(r.gate)
	eventually(t, "orphan cleared", func() bool {
		_, _, ok, _ := cache.Load("docs/sample.md")
		return !ok
	})
	svc.Close()

	if htmlPath, metaPath := cache.PathsFor("docs/sample.md"); fileExists(htmlPath) || fileExists(metaPath) {
		t.Fatal("orphan cache files remain on disk")
	}
	if _, err := svc.HTML("docs/sample.md"); !errors.Is(err, prerender.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestServiceCatalogRemovedBeforeStoreDropsEntry(t *testing.T) {
	// Removal observed by the catalog but the removed event not yet delivered:
	// the render path itself must clean up after Store.
	r := &stubRenderer{started: make(chan struct{}, 4), gate: make(chan struct{})}
	root, cat, svc := newStubService(t, r)
	cache := prerender.NewCache(root)
	abs := filepath.Join(root, "docs", "sample.md")

	errc := make(chan error, 1)
	go func() { _, err := svc.HTML("docs/sample.md"); errc <- err }()
	<-r.started
	cat.ApplyFSChange(abs, true) // event intentionally not delivered
	close(r.gate)
	if err := <-errc; !errors.Is(err, prerender.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	if _, _, ok, _ := cache.Load("docs/sample.md"); ok {
		t.Fatal("orphan cache entry left after Has re-check")
	}
}

func TestServiceCloseWaitsForConcurrentWarm(t *testing.T) {
	r := &stubRenderer{started: make(chan struct{}, 4), gate: make(chan struct{})}
	_, _, svc := newStubService(t, r)

	warmDone := make(chan struct{})
	go func() { svc.Warm(); close(warmDone) }()
	select {
	case <-r.started:
	case <-time.After(3 * time.Second):
		t.Fatal("warm did not start")
	}

	closeDone := make(chan struct{})
	go func() { svc.Close(); close(closeDone) }()
	select {
	case <-closeDone:
		t.Fatal("Close returned while Warm was still rendering")
	case <-time.After(100 * time.Millisecond):
	}

	close(r.gate)
	select {
	case <-closeDone:
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not return after Warm finished")
	}
	select {
	case <-warmDone:
	default:
		t.Fatal("Close returned before Warm returned")
	}
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func TestRendererID(t *testing.T) {
	_, _, svc := newTestService(t)
	if got := svc.RendererID("docs/sample.md"); got != "markdown-gfm-v3" {
		t.Fatalf("RendererID = %q", got)
	}
	if got := svc.RendererID("docs/page.html"); got != "" {
		t.Fatalf("RendererID for html = %q, want empty", got)
	}
}
