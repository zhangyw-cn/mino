package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestMarkdownRendererGFMAndCode(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	if r.ID() != "markdown-gfm-v1" {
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

func TestMarkdownRendererSanitize(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte(`<script>alert(1)</script>\n\nHello <em>x</em>`))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "<script") || strings.Contains(strings.ToLower(html), "alert(1)") {
		t.Fatalf("script survived: %s", html)
	}
	if !strings.Contains(html, "<em>") {
		t.Fatalf("safe markup stripped: %s", html)
	}
}

func TestRegistryPicksMarkdown(t *testing.T) {
	reg := prerender.NewRegistry(prerender.NewMarkdownRenderer())
	if reg.For("x.md") == nil || reg.For("x.html") != nil {
		t.Fatal("registry lookup")
	}
}
