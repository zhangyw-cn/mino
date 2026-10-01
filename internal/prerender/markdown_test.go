package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestMarkdownRendererGFMAndCode(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	if r.ID() != "markdown-gfm-v3" {
		t.Fatalf("id %q", r.ID())
	}
	if !r.CanHandle("docs/a.md") || r.CanHandle("a.html") {
		t.Fatal("CanHandle mismatch")
	}
	src := "# Hi\n\n|a|b|\n|-|-|\n|1|2|\n\n```js\nconst x = 1\n```\n\n```mermaid\ngraph TD; A-->B\n```\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<h1", "<table", `class="language-js"`, `class="language-mermaid"`, "graph TD"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
}

func TestMarkdownRendererTableAlignAndKbd(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("|left|right|center|\n|:--|--:|:-:|\n|a|b|c|\n\nPress <kbd>Ctrl</kbd>\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `text-align:left`) && !strings.Contains(html, `text-align: left`) {
		t.Fatalf("missing left align: %s", html)
	}
	if !strings.Contains(html, `text-align:right`) && !strings.Contains(html, `text-align: right`) {
		t.Fatalf("missing right align: %s", html)
	}
	if !strings.Contains(html, `text-align:center`) && !strings.Contains(html, `text-align: center`) {
		t.Fatalf("missing center align: %s", html)
	}
	if !strings.Contains(html, "<kbd>Ctrl</kbd>") {
		t.Fatalf("kbd stripped: %s", html)
	}
}

func TestMarkdownRendererSanitize(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	src := "<script>alert(1)</script>\n\n<iframe src=\"https://evil.test\"></iframe>\n\n" +
		"<img src=x onerror=alert(2)>\n\nHello <em>x</em>\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(html)
	for _, bad := range []string{"<script", "alert(1)", "<iframe", "evil.test", "onerror", "alert(2)"} {
		if strings.Contains(lower, bad) {
			t.Fatalf("%q survived sanitize: %s", bad, html)
		}
	}
	if !strings.Contains(html, "<em>x</em>") {
		t.Fatalf("safe markup stripped: %s", html)
	}
}

func TestMarkdownRendererTaskList(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("- [x] a\n- [ ] b\n"))
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(html, "<input"); n != 2 {
		t.Fatalf("want 2 checkbox inputs, got %d: %s", n, html)
	}
	if n := strings.Count(html, `type="checkbox"`); n != 2 {
		t.Fatalf("want 2 type=checkbox, got %d: %s", n, html)
	}
	if n := strings.Count(html, "checked"); n != 1 {
		t.Fatalf("want exactly 1 checked input, got %d: %s", n, html)
	}
	items := strings.Split(html, "<li>")[1:]
	if len(items) != 2 {
		t.Fatalf("want 2 list items, got %d: %s", len(items), html)
	}
	if !strings.Contains(items[0], "checked") {
		t.Fatalf("first item should be checked: %s", html)
	}
	if strings.Contains(items[1], "checked") {
		t.Fatalf("second item should be unchecked: %s", html)
	}
}

func TestMarkdownRendererDropsNonCheckboxInput(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte(`<input type="text" name="pwd">`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, `type="text"`) || strings.Contains(html, "name=") {
		t.Fatalf("non-checkbox input attrs survived: %s", html)
	}
}

func TestRegistryPicksMarkdown(t *testing.T) {
	reg := prerender.NewRegistry(prerender.NewMarkdownRenderer())
	if reg.For("x.md") == nil || reg.For("x.html") != nil {
		t.Fatal("registry lookup")
	}
}
