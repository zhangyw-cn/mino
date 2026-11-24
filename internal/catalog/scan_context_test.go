package catalog_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/ignore"
)

func TestScanContextStopsWhenCancelled(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "a.html"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	matcher, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, matcher)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := cat.ScanContext(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("ScanContext = %v, want context.Canceled", err)
	}
}
