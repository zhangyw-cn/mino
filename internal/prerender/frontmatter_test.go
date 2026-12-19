package prerender_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

func TestMarkdownRendererFrontMatterCard(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	src := "---\n" +
		"title: 我的笔记\n" +
		"tags:\n  - sre\n  - 值班\n" +
		"draft: false\n" +
		"meta:\n  author: me\n  count: 2\n" +
		"---\n" +
		"# Heading\n\nBody paragraph\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<div class="frontmatter">`,
		`<dt class="frontmatter-key">title</dt><dd class="frontmatter-value">我的笔记</dd>`,
		`<span class="frontmatter-tag">sre</span> <span class="frontmatter-tag">值班</span>`,
		`<dt class="frontmatter-key">draft</dt><dd class="frontmatter-value">false</dd>`,
		`<dt class="frontmatter-key">meta</dt>`,
		`<pre class="frontmatter-nested">author: me`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in %s", want, html)
		}
	}
	if strings.Contains(html, "<hr") || strings.Contains(html, "<h2") {
		t.Fatalf("front matter leaked as markdown: %s", html)
	}
	if strings.Index(html, `frontmatter-key">title`) > strings.Index(html, "<h1") {
		t.Fatalf("card not before body: %s", html)
	}
}

func TestMarkdownRendererFrontMatterEmpty(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("---\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "frontmatter") || strings.Contains(html, "<hr") || strings.Contains(html, "<h2") {
		t.Fatalf("empty front matter left output: %s", html)
	}
	if !strings.Contains(html, "<h1") {
		t.Fatalf("body lost: %s", html)
	}
}

func TestMarkdownRendererFrontMatterFallback(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	cases := []struct{ name, src string }{
		{"no closing delimiter", "---\ntitle: x\n# Hi\n"},
		{"invalid yaml", "---\ntitle: [unclosed\n---\n# Hi\n"},
		{"non mapping", "---\n- a\n- b\n---\n# Hi\n"},
		{"scalar", "---\nhello\n---\n# Hi\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html, err := r.Render([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(html, `class="frontmatter"`) {
				t.Fatalf("unexpected card: %s", html)
			}
			if !strings.Contains(html, "<h1") || !strings.Contains(html, "<hr") {
				t.Fatalf("source not rendered as markdown: %s", html)
			}
		})
	}
}

func TestMarkdownRendererFrontMatterEscapes(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	src := "---\n" +
		"title: '<img src=x onerror=alert(1)>'\n" +
		"\"<b>key</b>\": value\n" +
		"tags:\n  - '<script>alert(2)</script>'\n" +
		"---\nBody\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<img", "<script", "<b>key"} {
		if strings.Contains(html, bad) {
			t.Fatalf("%q survived as markup: %s", bad, html)
		}
	}
	for _, want := range []string{
		`&lt;img src=x onerror=alert(1)&gt;`,
		`&lt;b&gt;key&lt;/b&gt;`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing escaped text %q in %s", want, html)
		}
	}
}

func TestMarkdownRendererFrontMatterNotMath(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("---\ntitle: $x$\n---\nBody $y$\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `class="frontmatter-value">$x$<`) {
		t.Fatalf("front matter value altered: %s", html)
	}
	if strings.Contains(html, `<span class="math-inline">x</span>`) {
		t.Fatalf("front matter put through math: %s", html)
	}
	if !strings.Contains(html, `<span class="math-inline">y</span>`) {
		t.Fatalf("body math lost: %s", html)
	}
}

func TestMarkdownRendererFrontMatterTagsSearchable(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("---\ntags:\n  - alpha\n  - beta\n---\nBody\n"))
	if err != nil {
		t.Fatal(err)
	}
	lines := fulltext.Extract([]byte(html))
	if !slices.Contains(lines, "alpha beta") {
		t.Fatalf("tags not separated in search text: lines=%q html=%s", lines, html)
	}
	if slices.Contains(lines, "alphabeta") {
		t.Fatalf("tags merged in search text: lines=%q", lines)
	}

	html, err = r.Render([]byte("---\ntags:\n  - alpha\n---\nBody\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(html, `<dd class="frontmatter-value"><span class="frontmatter-tag">alpha</span></dd>`) {
		t.Fatalf("single tag has stray space: %s", html)
	}
}

func TestMarkdownRendererFrontMatterEdgeCases(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	t.Run("crlf and bom", func(t *testing.T) {
		html, err := r.Render([]byte("\ufeff---\r\ntitle: 你好\r\n---\r\n# Hi\r\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, `<dt class="frontmatter-key">title</dt><dd class="frontmatter-value">你好</dd>`) {
			t.Fatalf("crlf/bom card wrong: %s", html)
		}
		if !strings.Contains(html, "<h1") {
			t.Fatalf("body lost: %s", html)
		}
	})
	t.Run("indented delimiter in block scalar", func(t *testing.T) {
		src := "---\ndescription: |\n  line one\n  ---\n  line two\ntitle: x\n---\n# Hi\n"
		html, err := r.Render([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{`frontmatter-key">title`, "line one", "line two", "<h1"} {
			if !strings.Contains(html, want) {
				t.Fatalf("missing %q in %s", want, html)
			}
		}
		if strings.Contains(html, "<hr") {
			t.Fatalf("delimiter leaked: %s", html)
		}
	})
	t.Run("front matter only", func(t *testing.T) {
		html, err := r.Render([]byte("---\ntitle: only\n---\n"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(html, `class="frontmatter"`) || !strings.Contains(html, "only") {
			t.Fatalf("card missing: %s", html)
		}
		if strings.Contains(html, "<p") || strings.Contains(html, "<hr") || strings.Contains(html, "<h") {
			t.Fatalf("body markup appeared: %s", html)
		}
	})
	t.Run("null and non-string scalars", func(t *testing.T) {
		html, err := r.Render([]byte("---\ncount: 2\nready: true\nempty:\n---\nBody\n"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`<dt class="frontmatter-key">count</dt><dd class="frontmatter-value">2</dd>`,
			`<dt class="frontmatter-key">ready</dt><dd class="frontmatter-value">true</dd>`,
			`<dt class="frontmatter-key">empty</dt><dd class="frontmatter-value"></dd>`,
		} {
			if !strings.Contains(html, want) {
				t.Fatalf("missing %q in %s", want, html)
			}
		}
	})
}
