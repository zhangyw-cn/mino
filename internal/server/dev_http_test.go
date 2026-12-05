package server_test

import (
	"bytes"
	"context"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/ui"
)

func TestDevHTTPFetch(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	_, ts, _ := newTestServer(t)
	defer ts.Close()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" || strings.Contains(r.URL.Path, "secret") {
			body, _ := io.ReadAll(r.Body)
			if r.Header.Get("Authorization") != "Bearer super-secret-key" || string(body) != "super-secret-body" {
				t.Errorf("forwarded request path %s auth %q body %q", r.URL.Path, r.Header.Get("Authorization"), body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()

	payload := `{"method":"POST","url":"` + upstream.URL + `/secret-path?token=super-secret-query","headers":{"Authorization":"Bearer super-secret-key"},"body":"super-secret-body"}`
	res, body := devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", payload)
	if res.StatusCode != http.StatusOK || !strings.Contains(body, `"status":201`) || !strings.Contains(body, `"body":"{\"ok\":true}"`) {
		t.Fatalf("fetch status %d body %s", res.StatusCode, body)
	}
	logged := logs.String()
	if !strings.Contains(logged, "method=POST") || !strings.Contains(logged, "upstream=201") || !strings.Contains(logged, "duration=") {
		t.Fatalf("log %q", logged)
	}
	for _, secret := range []string{"super-secret-query", "super-secret-key", "super-secret-body", "secret-path", `{"ok":true}`} {
		if strings.Contains(logged, secret) {
			t.Fatalf("log leaked %s in %q", secret, logged)
		}
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", `{"method":"GET","url":"https://user:pass@example.com/a?token=super-secret-query"}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "地址无效") {
		t.Fatalf("userinfo status %d body %s", res.StatusCode, body)
	}
	if strings.Contains(logs.String(), "super-secret-query") || strings.Contains(logs.String(), "user:pass") {
		t.Fatalf("invalid url log %q", logs.String())
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", `{"method":"get","url":"https://example.com"}`)
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "方法无效") {
		t.Fatalf("method status %d body %s", res.StatusCode, body)
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", "{\"method\":\"GET\\nfake http fetch\",\"url\":\"https://example.com\"}")
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "方法无效") {
		t.Fatalf("newline method status %d body %s", res.StatusCode, body)
	}
	if strings.Contains(logs.String(), "\nfake http fetch") {
		t.Fatalf("log injection %q", logs.String())
	}

	res, body = devJSON(t, http.MethodPost, ts.URL+"/api/dev/http/fetch", strings.Repeat("x", 1<<20+1))
	if res.StatusCode != http.StatusBadRequest || !strings.Contains(body, "请求无效") {
		t.Fatalf("oversize status %d body %s", res.StatusCode, body)
	}

	hit := make(chan struct{})
	canceled := make(chan struct{})
	holding := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(hit)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-time.After(3 * time.Second):
		}
	}))
	defer holding.Close()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ts.URL+"/api/dev/http/fetch", strings.NewReader(`{"method":"GET","url":"`+holding.URL+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	done := make(chan struct{})
	go func() {
		res, err := http.DefaultClient.Do(req)
		if res != nil {
			data, readErr := io.ReadAll(res.Body)
			res.Body.Close()
			if readErr != nil {
				t.Errorf("client body: %v", readErr)
			} else if strings.Contains(string(data), "error") || strings.Contains(string(data), "上游超时") {
				t.Errorf("cancel wrote %s", data)
			}
		}
		_ = err
		close(done)
	}()
	select {
	case <-hit:
	case <-time.After(3 * time.Second):
		cancel()
		t.Fatal("upstream not called")
	}
	cancel()
	select {
	case <-canceled:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream request was not canceled")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("canceled request did not return")
	}
	cancelHost := strings.TrimPrefix(holding.URL, "http://")
	if !strings.Contains(logs.String(), "method=GET host="+cancelHost+" upstream=0") {
		t.Fatalf("cancel log %q", logs.String())
	}
}

func TestDevHTTPSDK(t *testing.T) {
	_, ts, _ := newTestServer(t)
	defer ts.Close()

	res, err := http.Get(ts.URL + "/api/dev/resource/sdk/http.js")
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status %d", res.StatusCode)
	}
	if res.Header.Get("Content-Type") != "text/javascript; charset=utf-8" {
		t.Fatalf("type %q", res.Header.Get("Content-Type"))
	}
	if res.Header.Get("Cache-Control") != "no-cache" {
		t.Fatalf("cache %q", res.Header.Get("Cache-Control"))
	}
	want, err := ui.FS.ReadFile("dist/sdk/http.js")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(body, want) {
		t.Fatalf("sdk len %d want %d", len(body), len(want))
	}
}
