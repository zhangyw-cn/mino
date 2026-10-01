package prerender_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestCacheStoreLoadFreshAndStale(t *testing.T) {
	root := t.TempDir()
	c := prerender.NewCache(root)
	rel := "docs/a.md"
	src := []byte("# Hi\n")
	path := filepath.Join(root, "docs", "a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, src, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Store(rel, "markdown-gfm-v1", info, src, "<h1>Hi</h1>\n"); err != nil {
		t.Fatal(err)
	}
	html, meta, ok, err := c.Load(rel)
	if err != nil || !ok || html != "<h1>Hi</h1>\n" || meta.Renderer != "markdown-gfm-v1" {
		t.Fatalf("load: html=%q meta=%+v ok=%v err=%v", html, meta, ok, err)
	}
	if !prerender.Fresh(meta, "markdown-gfm-v1", info, src) {
		t.Fatal("expected fresh")
	}
	if prerender.Fresh(meta, "markdown-gfm-v2", info, src) {
		t.Fatal("renderer bump must stale")
	}
	if err := c.Remove(rel); err != nil {
		t.Fatal(err)
	}
	_, _, ok, err = c.Load(rel)
	if err != nil || ok {
		t.Fatal("expected miss after remove")
	}
}
