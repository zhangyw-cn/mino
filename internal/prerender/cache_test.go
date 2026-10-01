package prerender_test

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	if err := c.Store(rel, "markdown-gfm-v3", info, src, "<h1>Hi</h1>\n"); err != nil {
		t.Fatal(err)
	}
	html, meta, ok, err := c.Load(rel)
	if err != nil || !ok || html != "<h1>Hi</h1>\n" || meta.Renderer != "markdown-gfm-v3" {
		t.Fatalf("load: html=%q meta=%+v ok=%v err=%v", html, meta, ok, err)
	}
	if !prerender.Fresh(meta, "markdown-gfm-v3", src) {
		t.Fatal("expected fresh")
	}
	if prerender.Fresh(meta, "markdown-gfm-v4", src) {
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

func TestFreshRejectsSameSizeDifferentContent(t *testing.T) {
	root := t.TempDir()
	c := prerender.NewCache(root)
	rel := "docs/a.md"
	srcA := []byte("# aaa\n")
	path := filepath.Join(root, "docs", "a.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, srcA, 0o644); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Store(rel, "markdown-gfm-v3", info, srcA, "<h1>aaa</h1>\n"); err != nil {
		t.Fatal(err)
	}
	_, meta, ok, err := c.Load(rel)
	if err != nil || !ok {
		t.Fatal(err)
	}
	srcB := []byte("# bbb\n") // same length, different bytes
	if len(srcA) != len(srcB) {
		t.Fatal("test requires same-size edit")
	}
	// Simulate coarse FS: keep meta mtime/size identical while content differs.
	meta.SourceMtimeNs = time.Now().UnixNano()
	meta.SourceSize = int64(len(srcB))
	sum := sha256.Sum256(srcA)
	meta.SourceSHA256 = hex.EncodeToString(sum[:])
	if prerender.Fresh(meta, "markdown-gfm-v3", srcB) {
		t.Fatal("same size/mtime must not keep stale content fresh")
	}
	if !prerender.Fresh(meta, "markdown-gfm-v3", srcA) {
		t.Fatal("matching sha must be fresh")
	}
}

func TestCacheLoadDropsOrphanHTML(t *testing.T) {
	root := t.TempDir()
	c := prerender.NewCache(root)
	rel := "docs/a.md"
	htmlPath, metaPath := c.PathsFor(rel)
	if err := os.MkdirAll(filepath.Dir(htmlPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(htmlPath, []byte("<p>orphan</p>"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, ok, err := c.Load(rel)
	if err != nil || ok {
		t.Fatalf("want miss, ok=%v err=%v", ok, err)
	}
	if _, err := os.Stat(htmlPath); !os.IsNotExist(err) {
		t.Fatal("orphan html should be removed")
	}
	_ = metaPath
}
