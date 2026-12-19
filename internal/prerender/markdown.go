package prerender

import (
	"bytes"
	"regexp"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/zhangyw-cn/mino/internal/catalog"
)

// MarkdownRenderer renders GFM Markdown to a sanitized HTML fragment.
type MarkdownRenderer struct {
	md     goldmark.Markdown
	policy *bluemonday.Policy
}

func NewMarkdownRenderer() *MarkdownRenderer {
	md := goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithRendererOptions(html.WithUnsafe()),
	)
	p := bluemonday.UGCPolicy()
	p.AllowAttrs("class", "id").Globally()
	// GFM task lists render as disabled checkbox inputs; no other input type.
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").OnElements("input")
	// goldmark emits text-align via style= on table cells; keep alignment only.
	p.AllowStyles("text-align").MatchingEnum("left", "right", "center", "justify").OnElements("th", "td")
	p.AllowElements("kbd")
	return &MarkdownRenderer{md: md, policy: p}
}

func (m *MarkdownRenderer) ID() string { return "markdown-gfm-v4" }

func (m *MarkdownRenderer) CanHandle(rel string) bool { return catalog.IsMarkdown(rel) }

func (m *MarkdownRenderer) Render(src []byte) (string, error) {
	source := string(src)
	root, body, ok := splitFrontMatter(source)
	card := ""
	if !ok {
		body = source
	} else if root != nil {
		var rendered bool
		card, rendered = renderFrontMatter(root)
		if !rendered {
			body = source
			card = ""
		}
	}
	pre := PreprocessMath(body)
	var buf bytes.Buffer
	if err := m.md.Convert([]byte(pre), &buf); err != nil {
		return "", err
	}
	return m.policy.Sanitize(card + buf.String()), nil
}
