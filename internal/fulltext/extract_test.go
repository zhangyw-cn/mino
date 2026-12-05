package fulltext

import (
	"slices"
	"strings"
	"testing"
)

func TestExtractSkipsScriptAndStyle(t *testing.T) {
	src := []byte(`<html><head><title>t</title></head><body>
<script>var secret = "code";</script>
<style>.a{color:red}</style>
<noscript>fallback</noscript>
<svg><text>vector</text></svg>
<p>visible</p></body></html>`)
	got := strings.Join(Extract(src), " | ")
	if got != "visible" {
		t.Fatalf("Extract = %q, want %q", got, "visible")
	}
}

func TestExtractBreaksBlocks(t *testing.T) {
	src := []byte(`<div>alpha</div><div>beta</div><ul><li>gamma</li><li>delta</li></ul>`)
	want := []string{"alpha", "beta", "gamma", "delta"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractKeepsPreLines(t *testing.T) {
	src := []byte(`<pre>line one
line two</pre>`)
	want := []string{"line one", "line two"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractMergesWhitespace(t *testing.T) {
	src := []byte(`<p>hello   world
next</p>`)
	want := []string{"hello world next"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractDecodesEntities(t *testing.T) {
	src := []byte(`<p>a &amp; b &lt;c&gt;</p>`)
	want := []string{"a & b <c>"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractEmpty(t *testing.T) {
	if got := Extract(nil); len(got) != 0 {
		t.Fatalf("Extract = %v, want empty", got)
	}
}

func TestExtractSurvivesBrokenMarkup(t *testing.T) {
	// The parser builds a best-effort tree; text is still recovered.
	src := []byte("<p>before<div><span>after</p></div></span><<<>")
	got := Extract(src)
	if len(got) == 0 {
		t.Fatal("Extract returned nothing for broken markup")
	}
	joined := strings.Join(got, " | ")
	if !strings.Contains(joined, "before") || !strings.Contains(joined, "after") {
		t.Fatalf("Extract = %q, want both before and after", joined)
	}
}

func TestExtractSkipsTemplateAndIframe(t *testing.T) {
	src := []byte(`<template>tpl text</template><iframe>fallback text</iframe><p>kept</p>`)
	want := []string{"kept"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractTreatsNBSPAsSpace(t *testing.T) {
	src := []byte("<p>a\u00a0b</p>")
	want := []string{"a b"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractBreaksDetailsAndSummary(t *testing.T) {
	src := []byte(`<details><summary>点击展开</summary>隐藏的正文</details>`)
	want := []string{"点击展开", "隐藏的正文"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}

func TestExtractBreaksTableCaptionAndSelect(t *testing.T) {
	src := []byte(`<table><caption>表格标题</caption><tr><td>单元格</td></tr></table><select><option>一</option><option>二</option></select>`)
	want := []string{"表格标题", "单元格", "一", "二"}
	if got := Extract(src); !slices.Equal(got, want) {
		t.Fatalf("Extract = %v, want %v", got, want)
	}
}
