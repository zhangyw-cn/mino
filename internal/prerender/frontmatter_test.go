package prerender_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

func frontMatterCard(t *testing.T, html string) string {
	t.Helper()
	start := strings.Index(html, `<div class="frontmatter">`)
	if start < 0 {
		t.Fatalf("missing front matter card: %s", html)
	}
	end := strings.Index(html[start:], `</dl></div>`)
	if end < 0 {
		t.Fatalf("unterminated front matter card: %s", html)
	}
	return html[start : start+end+len(`</dl></div>`)]
}

func frontMatterValue(t *testing.T, card, key string) string {
	t.Helper()
	marker := `<dt class="frontmatter-key">` + key + `</dt><dd class="frontmatter-value">`
	start := strings.Index(card, marker)
	if start < 0 {
		t.Fatalf("missing field %q in card: %s", key, card)
	}
	start += len(marker)
	end := strings.Index(card[start:], `</dd>`)
	if end < 0 {
		t.Fatalf("unterminated field %q in card: %s", key, card)
	}
	return card[start : start+end]
}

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

func TestMarkdownRendererFrontMatterEmptyForms(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	cases := []struct{ name, src string }{
		{"empty block", "---\n---\n# Hi\n"},
		{"comment only", "---\n# only a comment\n---\n# Hi\n"},
		{"empty mapping", "---\n{}\n---\n# Hi\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html, err := r.Render([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(html, "frontmatter") || strings.Contains(html, "only a comment") ||
				strings.Contains(html, "<hr") || strings.Contains(html, "<h2") {
				t.Fatalf("empty front matter left output: %s", html)
			}
			if !strings.Contains(html, "<h1") {
				t.Fatalf("body lost: %s", html)
			}
		})
	}
}

func TestMarkdownRendererFrontMatterMultiDocumentFallsBack(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	src := "---\ntitle: x\n...\nSome text\n---\n# Body\n\nBody paragraph\n"
	html, err := r.Render([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, `class="frontmatter"`) {
		t.Fatalf("unexpected card: %s", html)
	}
	for _, want := range []string{"Some text", "Body paragraph", "<h1"} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in fallback output: %s", want, html)
		}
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

func TestMarkdownRendererFrontMatterAliasesAndMergeKeys(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	cases := []struct {
		name  string
		src   string
		check func(t *testing.T, card string)
	}{
		{
			name: "scalar alias",
			src:  "---\ntitle: &title Aliased Title\ncopy: *title\n---\nBody\n",
			check: func(t *testing.T, card string) {
				for _, key := range []string{"title", "copy"} {
					if got := frontMatterValue(t, card, key); got != "Aliased Title" {
						t.Fatalf("%s = %q, want %q", key, got, "Aliased Title")
					}
				}
			},
		},
		{
			name: "sequence alias tags",
			src:  "---\ntags: &tags\n  - sre\n  - oncall\ncopy: *tags\n---\nBody\n",
			check: func(t *testing.T, card string) {
				want := `<span class="frontmatter-tag">sre</span> <span class="frontmatter-tag">oncall</span>`
				for _, key := range []string{"tags", "copy"} {
					if got := frontMatterValue(t, card, key); got != want {
						t.Fatalf("%s = %q, want %q", key, got, want)
					}
				}
			},
		},
		{
			name: "mapping merge with explicit override",
			src: "---\nbase: &base\n  owner: alice\n  role: editor\n  team: core\n" +
				"override:\n  <<: *base\n  role: admin\n---\nBody\n",
			check: func(t *testing.T, card string) {
				got := frontMatterValue(t, card, "override")
				for _, want := range []string{"owner: alice", "role: admin", "team: core"} {
					if !strings.Contains(got, want) {
						t.Fatalf("override %q missing from %q", want, got)
					}
				}
				if strings.Contains(got, "role: editor") {
					t.Fatalf("merged value overrode explicit key: %q", got)
				}
			},
		},
		{
			name: "sequence of mapping merges earlier wins",
			src: "---\nfirst: &first\n  owner: alice\n  team: core\n" +
				"second: &second\n  owner: bob\n  region: eu\n  team: docs\n" +
				"merged:\n  <<: [*first, *second]\n---\nBody\n",
			check: func(t *testing.T, card string) {
				got := frontMatterValue(t, card, "merged")
				for _, want := range []string{"owner: alice", "team: core", "region: eu"} {
					if !strings.Contains(got, want) {
						t.Fatalf("merged %q missing from %q", want, got)
					}
				}
				for _, bad := range []string{"owner: bob", "team: docs"} {
					if strings.Contains(got, bad) {
						t.Fatalf("later merge source overrode earlier source: %q", got)
					}
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			html, err := r.Render([]byte(tc.src))
			if err != nil {
				t.Fatal(err)
			}
			card := frontMatterCard(t, html)
			tc.check(t, card)
			for _, artifact := range []string{"!!merge", "<<", "&", "*"} {
				if strings.Contains(card, artifact) {
					t.Fatalf("YAML %q artifact remained in card: %s", artifact, card)
				}
			}
		})
	}
}

func TestMarkdownRendererFrontMatterCyclicAliasFallsBack(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("---\na: &a [*a]\n---\n# Body\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, `class="frontmatter"`) {
		t.Fatalf("unexpected card: %s", html)
	}
	if !strings.Contains(html, "<h1") || !strings.Contains(html, "Body") {
		t.Fatalf("body not rendered from source: %s", html)
	}
}

func TestMarkdownRendererFrontMatterAliasBombFallsBack(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	var b strings.Builder
	b.WriteString("---\na: &a [x]\n")
	prev := byte('a')
	for i := 1; i < 14; i++ {
		name := byte('a' + i)
		fmt.Fprintf(&b, "%c: &%c [*%c, *%c]\n", name, name, prev, prev)
		prev = name
	}
	b.WriteString("---\n# Body\n")

	html, err := r.Render([]byte(b.String()))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, `class="frontmatter"`) {
		t.Fatalf("unexpected card from alias bomb (output length %d)", len(html))
	}
	if !strings.Contains(html, "<h1") || !strings.Contains(html, "Body") {
		t.Fatalf("body not rendered from source: %s", html)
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
		src := "---\ncount: 2\nready: true\nempty:\n" +
			"explicit_null: null\nexplicit_tilde: ~\n" +
			"null_items:\n  - ~\n  - null\n---\nBody\n"
		html, err := r.Render([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`<dt class="frontmatter-key">count</dt><dd class="frontmatter-value">2</dd>`,
			`<dt class="frontmatter-key">ready</dt><dd class="frontmatter-value">true</dd>`,
			`<dt class="frontmatter-key">empty</dt><dd class="frontmatter-value"></dd>`,
			`<dt class="frontmatter-key">explicit_null</dt><dd class="frontmatter-value">null</dd>`,
			`<dt class="frontmatter-key">explicit_tilde</dt><dd class="frontmatter-value">~</dd>`,
			`<dt class="frontmatter-key">null_items</dt><dd class="frontmatter-value"><span class="frontmatter-tag">~</span> <span class="frontmatter-tag">null</span></dd>`,
		} {
			if !strings.Contains(html, want) {
				t.Fatalf("missing %q in %s", want, html)
			}
		}
	})
	t.Run("top level null is an empty block", func(t *testing.T) {
		for _, block := range []string{"null", "~", "!!null"} {
			src := "---\n" + block + "\n---\n# Body\n"
			html, err := r.Render([]byte(src))
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(html, `class="frontmatter"`) || strings.Contains(html, "<hr") {
				t.Fatalf("top level %s left output: %s", block, html)
			}
			if !strings.Contains(html, "<h1") {
				t.Fatalf("body lost for top level %s: %s", block, html)
			}
		}
	})
	t.Run("nested wrappers and complex key", func(t *testing.T) {
		src := "---\n" +
			"description: |\n  line one\n  line two\n" +
			"items:\n  - name: a\n    value: 1\n" +
			"? {x: 1}\n: value\n" +
			"---\nBody\n"
		html, err := r.Render([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		card := frontMatterCard(t, html)
		for _, key := range []string{"description", "items"} {
			got := frontMatterValue(t, card, key)
			if !strings.HasPrefix(got, `<pre class="frontmatter-nested">`) ||
				!strings.HasSuffix(got, `</pre>`) {
				t.Fatalf("%s not wrapped as nested pre: %q", key, got)
			}
		}
		if !strings.Contains(card, `<dt class="frontmatter-key">{x: 1}</dt><dd class="frontmatter-value">value</dd>`) {
			t.Fatalf("complex key not rendered in dt: %s", card)
		}
	})
}
