package fulltext

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// skipSubtree lists elements whose text never reaches the page.
var skipSubtree = map[string]bool{
	"head": true, "script": true, "style": true, "noscript": true,
	"template": true, "svg": true,
}

// breakTags lists elements that start a new text line.
var breakTags = map[string]bool{
	"br": true, "p": true, "div": true, "li": true, "tr": true, "td": true,
	"th": true, "table": true, "ul": true, "ol": true, "dl": true, "dt": true,
	"dd": true, "pre": true, "blockquote": true, "h1": true, "h2": true,
	"h3": true, "h4": true, "h5": true, "h6": true, "section": true,
	"article": true, "header": true, "footer": true, "nav": true,
	"aside": true, "main": true, "figure": true, "figcaption": true,
	"hr": true,
}

type extractor struct {
	lines []string
	cur   strings.Builder
	pre   int
}

// Extract returns the visible text of an HTML document, one element per block.
// Script, style, head, template and svg subtrees are skipped; <pre> keeps its
// line breaks, every other block merges them into one line.
func Extract(src []byte) []string {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		return crudeText(src)
	}
	ex := &extractor{}
	ex.walk(doc)
	ex.flush()
	return ex.lines
}

func (e *extractor) walk(n *html.Node) {
	switch n.Type {
	case html.TextNode:
		e.text(n.Data)
		return
	case html.ElementNode:
		name := strings.ToLower(n.Data)
		if skipSubtree[name] {
			return
		}
		if name == "pre" {
			e.pre++
		}
		if breakTags[name] {
			e.flush()
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			e.walk(c)
		}
		if breakTags[name] {
			e.flush()
		}
		if name == "pre" {
			e.pre--
		}
		return
	default:
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			e.walk(c)
		}
	}
}

func (e *extractor) text(s string) {
	s = strings.ReplaceAll(s, "\u00a0", " ")
	if e.pre > 0 {
		for i, part := range strings.Split(s, "\n") {
			if i > 0 {
				e.flush()
			}
			e.cur.WriteString(part)
		}
		return
	}
	e.cur.WriteString(s)
}

func (e *extractor) flush() {
	line := strings.Join(strings.Fields(e.cur.String()), " ")
	e.cur.Reset()
	if line != "" {
		e.lines = append(e.lines, line)
	}
}

// crudeText is the fallback for bytes the HTML parser cannot handle: strip
// everything between angle brackets and keep the rest.
func crudeText(src []byte) []string {
	var b strings.Builder
	depth := 0
	for _, r := range string(src) {
		switch {
		case r == '<':
			depth++
		case r == '>':
			if depth > 0 {
				depth--
			}
		case depth == 0:
			b.WriteRune(r)
		}
	}
	out := make([]string, 0, 8)
	for _, line := range strings.Split(b.String(), "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			out = append(out, line)
		}
	}
	return out
}
