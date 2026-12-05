package fulltext

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// skipSubtree lists elements whose text never reaches the page.
var skipSubtree = map[string]struct{}{
	"head": {}, "script": {}, "style": {}, "noscript": {},
	"template": {}, "svg": {}, "iframe": {},
}

// breakTags lists elements that start a new text line.
var breakTags = map[string]struct{}{
	"br": {}, "p": {}, "div": {}, "li": {}, "tr": {}, "td": {},
	"th": {}, "table": {}, "ul": {}, "ol": {}, "dl": {}, "dt": {},
	"dd": {}, "pre": {}, "blockquote": {}, "h1": {}, "h2": {},
	"h3": {}, "h4": {}, "h5": {}, "h6": {}, "section": {},
	"article": {}, "header": {}, "footer": {}, "nav": {},
	"aside": {}, "main": {}, "figure": {}, "figcaption": {}, "hr": {},
	"address": {}, "caption": {}, "details": {}, "dialog": {}, "fieldset": {},
	"hgroup": {}, "legend": {}, "menu": {}, "option": {}, "output": {},
	"select": {}, "summary": {}, "textarea": {},
}

type extractor struct {
	lines []string
	cur   strings.Builder
	pre   int
}

// Extract returns the visible text of an HTML document, one element per block.
// Script, style, head, template, svg and iframe subtrees are skipped; <pre>
// keeps its line breaks, every other block merges them into one line.
func Extract(src []byte) []string {
	doc, err := html.Parse(bytes.NewReader(src))
	if err != nil {
		// x/net/html builds a best-effort tree, so this is unreachable for a
		// byte slice; keep the guard so a future reader-based caller degrades
		// instead of panicking.
		return nil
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
		if _, ok := skipSubtree[name]; ok {
			return
		}
		if name == "pre" {
			e.pre++
		}
		if _, ok := breakTags[name]; ok {
			e.flush()
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			e.walk(c)
		}
		if _, ok := breakTags[name]; ok {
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
