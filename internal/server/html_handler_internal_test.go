package server

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

type failRenderer struct{}

func (failRenderer) ID() string                    { return "fail-v1" }
func (failRenderer) CanHandle(rel string) bool     { return catalog.IsMarkdown(rel) }
func (failRenderer) Render([]byte) (string, error) { return "", errors.New("boom") }

func TestHTMLHandlerPathEscapeAndRenderError(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "notes", "readme.md"), []byte("# Hi\n"), 0o644); err != nil {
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

	okPre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	t.Cleanup(okPre.Close)
	okSrv := New(root, "demo", "", cat, NewHub(), okPre)

	// Call handler directly so ServeMux path cleaning cannot rewrite ../.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/html/ignored", nil)
	req.URL.Path = "/api/html/../notes/readme.md"
	okSrv.htmlHandler(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("escape status = %d, want 404; body=%q", rec.Code, rec.Body.String())
	}

	failPre := prerender.NewService(root, cat, prerender.NewRegistry(failRenderer{}), 1)
	t.Cleanup(failPre.Close)
	// Clear any warm cache from okPre so HTML must re-render through failRenderer.
	_ = prerender.NewCache(root).Remove("notes/readme.md")
	failSrv := New(root, "demo", "", cat, NewHub(), failPre)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/html/notes/readme.md", nil)
	failSrv.htmlHandler(rec, req)
	if rec.Code != http.StatusInternalServerError {
		body, _ := io.ReadAll(rec.Body)
		t.Fatalf("status = %d, want 500; body=%q", rec.Code, body)
	}
	if !strings.Contains(rec.Body.String(), "render failed") {
		t.Fatalf("body = %q", rec.Body.String())
	}

	nilSrv := New(root, "demo", "", cat, NewHub(), nil)
	rec = httptest.NewRecorder()
	req = httptest.NewRequest(http.MethodGet, "/api/html/notes/readme.md", nil)
	nilSrv.htmlHandler(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("nil pre status = %d", rec.Code)
	}
}
