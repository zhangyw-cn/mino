package prerender

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"
)

type frontMatterField struct {
	key    string
	values []string // each item of a scalar-only sequence; nil otherwise
	text   string   // scalar text, or YAML text for a nested value
	chips  bool     // render values as chips when true
	nested bool     // render text inside <pre> when true
}

// splitFrontMatter returns the mapping node of the leading YAML block and the
// remaining markdown body. ok is false when the block is not closed, the YAML
// is invalid, or the top-level value is not a mapping. An empty block
// (including a comment-only block) returns root=nil and ok=true. Callers
// render the whole original source when ok is false.
func splitFrontMatter(src string) (root *yaml.Node, body string, ok bool) {
	rest := strings.TrimPrefix(src, "\ufeff")

	lineEnd := strings.IndexByte(rest, '\n')
	if lineEnd == -1 || !isFrontMatterDelimiter(rest[:lineEnd]) {
		return nil, "", false
	}
	yamlStart := lineEnd + 1

	for pos := yamlStart; pos <= len(rest); {
		next := strings.IndexByte(rest[pos:], '\n')
		var line string
		if next == -1 {
			line = rest[pos:]
		} else {
			line = rest[pos : pos+next]
		}
		if isFrontMatterDelimiter(line) {
			if next == -1 {
				body = ""
			} else {
				body = rest[pos+next+1:]
			}
			root, ok = parseFrontMatter(rest[yamlStart:pos])
			if !ok {
				return nil, "", false
			}
			return root, body, true
		}
		if next == -1 {
			break
		}
		pos += next + 1
	}
	return nil, "", false
}

func isFrontMatterDelimiter(line string) bool {
	return strings.TrimRight(line, " \t\r") == "---"
}

func parseFrontMatter(text string) (*yaml.Node, bool) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, true
		}
		return nil, false
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		// A second document, trailing content after an explicit document end,
		// or any other decoder error means this is not exactly one YAML document.
		return nil, false
	}

	node := &doc
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil, true
		}
		node = node.Content[0]
	}
	resolved, ok := resolveYAMLNode(node)
	if !ok {
		return nil, false
	}
	if resolved.Kind == 0 || (resolved.Kind == yaml.ScalarNode && resolved.Tag == "!!null") {
		return nil, true
	}
	if resolved.Kind != yaml.MappingNode {
		return nil, false
	}
	return resolved, true
}

// maxResolvedNodes bounds alias and merge expansion so a small alias graph
// cannot make resolution or the final yaml.Marshal blow up exponentially.
const maxResolvedNodes = 10000

// yamlResolver expands aliases and merge keys into standalone nodes. It also
// clears anchors so marshaled values never contain anchor or alias syntax.
type yamlResolver struct {
	visiting map[*yaml.Node]bool
	resolved int
}

func resolveYAMLNode(node *yaml.Node) (*yaml.Node, bool) {
	r := yamlResolver{visiting: make(map[*yaml.Node]bool)}
	return r.resolve(node)
}

func (r *yamlResolver) resolve(node *yaml.Node) (*yaml.Node, bool) {
	if node == nil {
		return nil, false
	}
	if node.Kind == yaml.AliasNode {
		if node.Alias == nil || r.visiting[node.Alias] {
			return nil, false
		}
		return r.resolve(node.Alias)
	}
	if r.visiting[node] {
		return nil, false
	}
	r.visiting[node] = true
	defer delete(r.visiting, node)
	if r.resolved >= maxResolvedNodes {
		return nil, false
	}
	r.resolved++

	switch node.Kind {
	case yaml.ScalarNode:
		return &yaml.Node{
			Kind:   yaml.ScalarNode,
			Style:  node.Style,
			Tag:    node.Tag,
			Value:  node.Value,
			Line:   node.Line,
			Column: node.Column,
		}, true
	case yaml.SequenceNode:
		out := &yaml.Node{
			Kind:   yaml.SequenceNode,
			Style:  node.Style,
			Tag:    node.Tag,
			Line:   node.Line,
			Column: node.Column,
		}
		for _, child := range node.Content {
			resolved, ok := r.resolve(child)
			if !ok {
				return nil, false
			}
			out.Content = append(out.Content, resolved)
		}
		return out, true
	case yaml.MappingNode:
		return r.resolveMapping(node)
	default:
		return nil, false
	}
}

type yamlMappingEntry struct {
	key     *yaml.Node
	value   *yaml.Node
	merge   []*yaml.Node
	isMerge bool
}

func (r *yamlResolver) resolveMapping(node *yaml.Node) (*yaml.Node, bool) {
	entries := make([]yamlMappingEntry, 0, len(node.Content)/2)
	explicit := make(map[string]bool)
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, ok := r.resolve(node.Content[i])
		if !ok {
			return nil, false
		}
		if isMergeKey(key) {
			value, ok := r.resolve(node.Content[i+1])
			if !ok {
				return nil, false
			}
			sources, ok := mergeSources(value)
			if !ok {
				return nil, false
			}
			entries = append(entries, yamlMappingEntry{merge: sources, isMerge: true})
			continue
		}
		value, ok := r.resolve(node.Content[i+1])
		if !ok {
			return nil, false
		}
		explicit[mappingKeyID(key)] = true
		entries = append(entries, yamlMappingEntry{key: key, value: value})
	}

	out := &yaml.Node{
		Kind:   yaml.MappingNode,
		Style:  node.Style,
		Tag:    node.Tag,
		Line:   node.Line,
		Column: node.Column,
	}
	index := make(map[string]int)

	for _, entry := range entries {
		if !entry.isMerge {
			id := mappingKeyID(entry.key)
			if pos, exists := index[id]; exists {
				out.Content[pos*2+1] = entry.value
				continue
			}
			index[id] = len(out.Content) / 2
			out.Content = append(out.Content, entry.key, entry.value)
			continue
		}
		for _, source := range entry.merge {
			for i := 0; i+1 < len(source.Content); i += 2 {
				key, value := source.Content[i], source.Content[i+1]
				id := mappingKeyID(key)
				if explicit[id] {
					continue
				}
				if _, exists := index[id]; exists {
					continue
				}
				index[id] = len(out.Content) / 2
				out.Content = append(out.Content, key, value)
			}
		}
	}
	return out, true
}

func isMergeKey(key *yaml.Node) bool {
	return key.Kind == yaml.ScalarNode && key.Tag == "!!merge"
}

func mergeSources(value *yaml.Node) ([]*yaml.Node, bool) {
	switch value.Kind {
	case yaml.MappingNode:
		return []*yaml.Node{value}, true
	case yaml.SequenceNode:
		sources := make([]*yaml.Node, 0, len(value.Content))
		for _, item := range value.Content {
			if item.Kind != yaml.MappingNode {
				return nil, false
			}
			sources = append(sources, item)
		}
		return sources, true
	default:
		return nil, false
	}
}

func mappingKeyID(node *yaml.Node) string {
	if node.Kind == yaml.ScalarNode {
		return "scalar:" + node.Tag + ":" + node.Value
	}
	data, err := yaml.Marshal(node)
	if err != nil {
		return "node:" + fmt.Sprintf("%p", node)
	}
	return "node:" + string(data)
}

// renderFrontMatter renders a mapping node as card HTML. It returns an empty
// string when there are no fields, and ok=false when a value cannot be
// marshaled so the caller can fall back to rendering the whole source.
func renderFrontMatter(root *yaml.Node) (string, bool) {
	if root == nil || root.Kind != yaml.MappingNode {
		return "", true
	}
	fields, ok := frontMatterFields(root)
	if !ok {
		return "", false
	}
	if len(fields) == 0 {
		return "", true
	}

	var b strings.Builder
	b.WriteString(`<div class="frontmatter"><dl class="frontmatter-fields">`)
	for _, field := range fields {
		b.WriteString(`<div class="frontmatter-field"><dt class="frontmatter-key">`)
		b.WriteString(escapeHTML(field.key))
		b.WriteString(`</dt><dd class="frontmatter-value">`)
		switch {
		case field.chips:
			for i, value := range field.values {
				if i > 0 {
					b.WriteByte(' ')
				}
				b.WriteString(`<span class="frontmatter-tag">`)
				b.WriteString(escapeHTML(value))
				b.WriteString(`</span>`)
			}
		case field.nested:
			b.WriteString(`<pre class="frontmatter-nested">`)
			b.WriteString(escapeHTML(field.text))
			b.WriteString(`</pre>`)
		default:
			b.WriteString(escapeHTML(field.text))
		}
		b.WriteString(`</dd></div>`)
	}
	b.WriteString(`</dl></div>`)
	return b.String(), true
}

func frontMatterFields(root *yaml.Node) ([]frontMatterField, bool) {
	fields := make([]frontMatterField, 0, len(root.Content)/2)
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		keyText, ok := frontMatterKey(key)
		if !ok {
			return nil, false
		}
		field := frontMatterField{key: keyText}
		switch {
		case value.Kind == yaml.SequenceNode && allScalars(value):
			field.chips = true
			for _, item := range value.Content {
				field.values = append(field.values, scalarText(item))
			}
		case value.Kind == yaml.ScalarNode && !strings.Contains(value.Value, "\n"):
			field.text = scalarText(value)
		default:
			text, ok := yamlNodeText(value)
			if !ok {
				return nil, false
			}
			field.nested = true
			field.text = text
		}
		fields = append(fields, field)
	}
	return fields, true
}

func frontMatterKey(key *yaml.Node) (string, bool) {
	if key.Kind == yaml.ScalarNode {
		return key.Value, true
	}
	return yamlNodeText(key)
}

func allScalars(seq *yaml.Node) bool {
	for _, item := range seq.Content {
		if item.Kind != yaml.ScalarNode {
			return false
		}
	}
	return true
}

func scalarText(node *yaml.Node) string {
	// Explicit nulls such as "null" and "~" keep their literal YAML text, while
	// an implicit empty value has no value to display.
	if node.Tag == "!!null" && node.Value == "" {
		return ""
	}
	return node.Value
}

func yamlNodeText(node *yaml.Node) (string, bool) {
	data, err := yaml.Marshal(node)
	if err != nil {
		return "", false
	}
	return strings.TrimSpace(string(data)), true
}
