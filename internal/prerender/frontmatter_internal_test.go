package prerender

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestRenderFrontMatterPropagatesMarshalErrors(t *testing.T) {
	root := &yaml.Node{
		Kind: yaml.MappingNode,
		Content: []*yaml.Node{
			{Kind: yaml.ScalarNode, Tag: "!!str", Value: "nested"},
			{
				Kind: yaml.MappingNode,
				Content: []*yaml.Node{
					{Kind: yaml.ScalarNode, Tag: "!!str", Value: "bad"},
					{Kind: yaml.ScalarNode, Tag: "!!binary", Value: "\xff"},
				},
			},
		},
	}

	html, ok := renderFrontMatter(root)
	if ok {
		t.Fatalf("renderFrontMatter accepted a node that cannot be marshaled: %q", html)
	}
	if html != "" {
		t.Fatalf("renderFrontMatter returned partial output on error: %q", html)
	}
}
