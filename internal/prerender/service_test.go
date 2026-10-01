package prerender_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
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
	if _, _, ok, _ := cache.Load("docs/sample.md"); ok {
		t.Fatal("cache should be removed")
	}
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
	if !ok || meta.Renderer != "markdown-gfm-v1" {
		t.Fatalf("meta = %+v ok=%v", meta, ok)
	}
}

func TestServiceHTMLServesFreshCache(t *testing.T) {
	root, _, svc := newTestService(t)
	cache := prerender.NewCache(root)
	src, _ := os.ReadFile(filepath.Join(root, "docs", "sample.md"))
	info, _ := os.Stat(filepath.Join(root, "docs", "sample.md"))
	if err := cache.Store("docs/sample.md", "markdown-gfm-v1", info, src, "<p>from-cache</p>"); err != nil {
		t.Fatal(err)
	}
	html, err := svc.HTML("docs/sample.md")
	if err != nil || html != "<p>from-cache</p>" {
		t.Fatalf("html = %q, %v", html, err)
	}
}

func TestServiceHandleEventsIgnoresHTML(t *testing.T) {
	root, _, svc := newTestService(t)
	svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "docs/page.html"}})
	svc.Close()
	if _, _, ok, _ := prerender.NewCache(root).Load("docs/page.html"); ok {
		t.Fatal("HTML-only event must not create cache")
	}
}
