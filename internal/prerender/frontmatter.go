package prerender

import (
	"strings"

	"gopkg.in/yaml.v3"
)

type frontMatterField struct {
	key    string
	values []string // 纯标量数组的每项；不是数组时为 nil
	text   string   // 标量文本，或嵌套值的 YAML 文本
	chips  bool     // true 时渲染 values 为胶囊
	nested bool     // true 时 text 渲染为 <pre>
}

// splitFrontMatter 返回完整前导 YAML 块的映射节点和剩余正文。
// 没有完整块、YAML 报错或顶层不是映射时 ok=false；空块（含只有注释）
// 返回 root=nil、ok=true。调用方在 ok=false 时渲染整篇原文。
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
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, false
	}
	node := &doc
	if node.Kind == yaml.DocumentNode {
		if len(node.Content) == 0 {
			return nil, true
		}
		node = node.Content[0]
	}
	if node.Kind == 0 || (node.Kind == yaml.ScalarNode && node.Tag == "!!null") {
		return nil, true
	}
	if node.Kind != yaml.MappingNode {
		return nil, false
	}
	return node, true
}

// renderFrontMatter 把映射节点渲染为卡片 HTML；没有字段时返回空字符串。
func renderFrontMatter(root *yaml.Node) string {
	if root == nil || root.Kind != yaml.MappingNode {
		return ""
	}
	fields := frontMatterFields(root)
	if len(fields) == 0 {
		return ""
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
	return b.String()
}

func frontMatterFields(root *yaml.Node) []frontMatterField {
	fields := make([]frontMatterField, 0, len(root.Content)/2)
	for i := 0; i+1 < len(root.Content); i += 2 {
		key, value := root.Content[i], root.Content[i+1]
		field := frontMatterField{key: frontMatterKey(key)}
		switch {
		case value.Kind == yaml.SequenceNode && allScalars(value):
			field.chips = true
			for _, item := range value.Content {
				field.values = append(field.values, scalarText(item))
			}
		case value.Kind == yaml.MappingNode || value.Kind == yaml.SequenceNode ||
			(value.Kind == yaml.ScalarNode && strings.Contains(value.Value, "\n")):
			field.nested = true
			field.text = yamlNodeText(value)
		case value.Kind == yaml.ScalarNode:
			field.text = scalarText(value)
		default:
			field.nested = true
			field.text = yamlNodeText(value)
		}
		fields = append(fields, field)
	}
	return fields
}

func frontMatterKey(key *yaml.Node) string {
	if key.Kind == yaml.ScalarNode {
		return key.Value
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
	if node.Tag == "!!null" {
		return ""
	}
	return node.Value
}

func yamlNodeText(node *yaml.Node) string {
	data, err := yaml.Marshal(node)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
