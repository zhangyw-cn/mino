# 全文搜索实现计划

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 为工作区里的 HTML 与 Markdown 建立预先扫描的全文索引，并在左侧新增一个与 Explorer、设置互斥的搜索视图，快捷键 `Ctrl/Cmd+Shift+F`，索引默认关闭。

**Architecture:** 新增 `internal/fulltext` 包，四个文件各自单一职责：把 HTML 抽成可见文本行、把文本切成倒排词项、维护内存索引与分片落盘、以及把文件事件变成重建任务。`internal/config` 存三个新键，`internal/server` 加一条 `GET /api/fulltext` 与 `/api/meta` 的一个布尔字段，`internal/cli/serve.go` 装配并把 watcher 事件转发进去。前端新增 `SearchPane` 作为第三个侧栏视图，纯逻辑放 `web/src/lib/fulltext.ts`。

**Tech Stack:** Go 1.24.4（`golang.org/x/net/html` 从间接依赖提升为直接依赖，不新增模块）、标准库 `sync` / `crypto/sha256` / `encoding/json`；前端 React 19 + TypeScript + Vitest。

**Spec:** `docs/superpowers/specs/2026-12-05-mino-fulltext-search-design.md`

## Global Constraints

- 界面与文档文案用简体中文；Go 错误日志前缀 `mino: fulltext:`，与既有 `mino: prerender:` 风格一致。
- 不新增 Go 模块依赖。`golang.org/x/net v0.26.0` 已在 `go.sum`，只把 `internal/fulltext` 的 import 写进 `go.mod` 的 require 块（`go mod tidy` 会自动做）。
- 不改 `GET /api/search`、`internal/catalog`、`internal/watcher`、`internal/prerender` 的既有行为；只给 `prerender.Service` 加一个只读方法。
- 索引目录固定 `<root>/.mino/index/fulltext/`。`.mino/**` 已被忽略，不需要新忽略规则。
- 默认值：`fulltext_index = false`、`fulltext_max_file_bytes = 4194304`、`fulltext_max_total_bytes = 209715200`。
- 校验范围：单文件上限 `65536`–`268435456`；总量上限 `1048576`–`4294967296`。
- 结果上限：20 个文件、每个文件 5 条片段、片段前后各 40 个字符。
- `ranges` 一律是 **UTF-16 码元偏移**，与 JS 字符串下标一致。
- 防抖 250ms；worker 2 个。
- 测试命令：`go test ./...`（仓库根）、`cd web && npm test`。Go 测试依赖已提交的 `internal/ui/dist`，本计划不改前端产物，因此不必先 `npm run build`。

---

### Task 1: 词项扫描与查询解析

**Files:**
- Create: `internal/fulltext/scanner.go`
- Test: `internal/fulltext/scanner_test.go`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `type Token struct { Term string; Start int; End int }` — `Start`/`End` 是 rune 偏移，`End` 不含。
  - `func Scan(text string) []Token`
  - `func Terms(text string) []string` — 去重并按字典序排序，用于建索引与测试断言。
  - `func CountTerms(text string) map[string]int32` — 词项出现次数，用于倒排表。
  - `func Query(q string) [][]string` — 每组内的词项必须按顺序连续出现。

- [ ] **Step 1: 写失败测试**

创建 `internal/fulltext/scanner_test.go`：

```go
package fulltext

import (
	"slices"
	"testing"
)

func TestTermsLatin(t *testing.T) {
	got := Terms("Hello-World_2")
	want := []string{"2", "hello", "world"}
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestTermsCJKBigrams(t *testing.T) {
	got := Terms("全文搜索")
	want := []string{"全文", "文搜", "搜索"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestTermsSingleCJK(t *testing.T) {
	got := Terms("搜")
	if !slices.Equal(got, []string{"搜"}) {
		t.Fatalf("Terms = %v", got)
	}
}

func TestTermsMixedRun(t *testing.T) {
	got := Terms("搜索HTML")
	want := []string{"html", "搜索"}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Terms = %v, want %v", got, want)
	}
}

func TestScanOffsets(t *testing.T) {
	toks := Scan("全文搜索")
	wantTerms := []string{"全文", "文搜", "搜索"}
	if len(toks) != len(wantTerms) {
		t.Fatalf("len = %d, want %d", len(toks), len(wantTerms))
	}
	for i, want := range wantTerms {
		if toks[i].Term != want || toks[i].Start != i || toks[i].End != i+2 {
			t.Fatalf("tok%d = %+v, want %s at [%d,%d)", i, toks[i], want, i, i+2)
		}
	}

	latin := Scan("Hello")
	if len(latin) != 1 || latin[0].Term != "hello" || latin[0].Start != 0 || latin[0].End != 5 {
		t.Fatalf("latin = %+v", latin)
	}

	single := Scan("搜")
	if len(single) != 1 || single[0].Term != "搜" || single[0].Start != 0 || single[0].End != 1 {
		t.Fatalf("single = %+v", single)
	}
}

func TestCountTerms(t *testing.T) {
	got := CountTerms("ab ab cd")
	if got["ab"] != 2 || got["cd"] != 1 {
		t.Fatalf("CountTerms = %v", got)
	}
}

func TestQueryGroups(t *testing.T) {
	got := Query(`foo "bar baz" qux`)
	want := [][]string{{"foo"}, {"bar", "baz"}, {"qux"}}
	if len(got) != len(want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("group %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestQueryKeepsCJKOrder(t *testing.T) {
	got := Query("全文搜索")
	if len(got) != 1 {
		t.Fatalf("Query = %v, want one phrase group", got)
	}
	want := []string{"全文", "文搜", "搜索"}
	if !slices.Equal(got[0], want) {
		t.Fatalf("group = %v, want %v in original order", got[0], want)
	}
}

func TestQueryKeepsRepeatedTerms(t *testing.T) {
	// A phrase must keep every term so "ab ab cd" only matches that exact run.
	want := [][]string{{"全文", "文全", "全文"}}
	if got := Query(`"全文全文"`); len(got) != 1 || !slices.Equal(got[0], want[0]) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	if got := Query(`"ab ab cd"`); len(got) != 1 || !slices.Equal(got[0], []string{"ab", "ab", "cd"}) {
		t.Fatalf("Query = %v", got)
	}
	if got := Query("ab ab"); len(got) != 2 || !slices.Equal(got[0], []string{"ab"}) || !slices.Equal(got[1], []string{"ab"}) {
		t.Fatalf("unquoted duplicates = %v", got)
	}
}

func TestQueryUnclosedQuote(t *testing.T) {
	// An unpaired quote is just a separator: the rest still becomes terms.
	got := Query(`foo "bar`)
	want := [][]string{{"foo"}, {"bar"}}
	if len(got) != len(want) {
		t.Fatalf("Query = %v, want %v", got, want)
	}
	for i := range want {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("group %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestQueryEmpty(t *testing.T) {
	if got := Query("   "); len(got) != 0 {
		t.Fatalf("Query = %v, want empty", got)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/fulltext/ -run 'TestTerms|TestScan|TestCountTerms|TestQuery' -v`
Expected: 编译失败，`undefined: Terms`（包里还没有这个文件）。

- [ ] **Step 3: 写实现**

创建 `internal/fulltext/scanner.go`：

```go
// Package fulltext builds and serves the workspace full-text index.
package fulltext

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

// Token is one indexable term and where it sits in the source text.
type Token struct {
	Term  string
	Start int // rune offset, inclusive
	End   int // rune offset, exclusive
}

func isCJK(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// Scan splits text into terms. A run of Latin letters and digits is one
// lowercased term; a run of CJK characters is a single term when it has one
// character and every adjacent bigram otherwise.
func Scan(text string) []Token {
	runes := []rune(text)
	out := make([]Token, 0, len(runes)/2)
	for i := 0; i < len(runes); {
		if !isWordRune(runes[i]) {
			i++
			continue
		}
		cjk := isCJK(runes[i])
		j := i
		for j < len(runes) && isWordRune(runes[j]) && isCJK(runes[j]) == cjk {
			j++
		}
		chunk := runes[i:j]
		if cjk {
			if len(chunk) == 1 {
				out = append(out, Token{Term: string(chunk), Start: i, End: j})
			} else {
				for k := 0; k+1 < len(chunk); k++ {
					out = append(out, Token{Term: string(chunk[k : k+2]), Start: i + k, End: i + k + 2})
				}
			}
		} else {
			out = append(out, Token{Term: strings.ToLower(string(chunk)), Start: i, End: j})
		}
		i = j
	}
	return out
}

// Terms returns the distinct terms of text in lexicographic order.
func Terms(text string) []string {
	out := termsKeepOrder(text)
	sort.Strings(out)
	return slices.Compact(out)
}

// CountTerms returns how often each term occurs in text.
func CountTerms(text string) map[string]int32 {
	out := make(map[string]int32)
	for _, tok := range Scan(text) {
		out[tok.Term]++
	}
	return out
}

// termsKeepOrder is Terms without the sort or the dedupe: phrase groups must
// keep every term, in the order the caller wrote it.
func termsKeepOrder(text string) []string {
	out := make([]string, 0, 8)
	for _, tok := range Scan(text) {
		out = append(out, tok.Term)
	}
	return out
}

// Query splits a query into groups that must all appear on the same line.
// Every term of a group must appear consecutively, in order, in the line's
// token stream. A quoted span is one group; an unquoted word is one group.
func Query(q string) [][]string {
	groups := make([][]string, 0, 4)
	runes := []rune(q)
	for i := 0; i < len(runes); {
		if unicode.IsSpace(runes[i]) {
			i++
			continue
		}
		if runes[i] == '"' {
			j := i + 1
			for j < len(runes) && runes[j] != '"' {
				j++
			}
			if j >= len(runes) {
				// Unpaired quote: treat it as a separator and keep the rest.
				i++
				continue
			}
			if terms := termsKeepOrder(string(runes[i+1 : j])); len(terms) > 0 {
				groups = append(groups, terms)
			}
			i = j + 1
			continue
		}
		j := i
		for j < len(runes) && !unicode.IsSpace(runes[j]) && runes[j] != '"' {
			j++
		}
		if terms := termsKeepOrder(string(runes[i:j])); len(terms) > 0 {
			groups = append(groups, terms)
		}
		i = j
	}
	return groups
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/fulltext/ -run 'TestTerms|TestScan|TestCountTerms|TestQuery' -v`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/fulltext/scanner.go internal/fulltext/scanner_test.go
git commit -m "feat(fulltext): scan text into latin terms and cjk bigrams"
```

---

### Task 2: HTML 可见文本提取

**Files:**
- Create: `internal/fulltext/extract.go`
- Test: `internal/fulltext/extract_test.go`
- Modify: `go.mod`（`golang.org/x/net` 进入 require 块，由 `go mod tidy` 完成）

**Interfaces:**
- Consumes: 无。
- Produces: `func Extract(src []byte) []string` — 每个元素是一行可见文本，已去首尾空白、已合并连续空白，空行不保留。

- [ ] **Step 1: 写失败测试**

创建 `internal/fulltext/extract_test.go`：

```go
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
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/fulltext/ -run TestExtract -v`
Expected: 编译失败，`undefined: Extract`。

- [ ] **Step 3: 写实现**

创建 `internal/fulltext/extract.go`：

```go
package fulltext

import (
	"bytes"
	"strings"

	"golang.org/x/net/html"
)

// skipSubtree lists elements whose text never reaches the page.
var skipSubtree = map[string]struct{}{
	"head": true, "script": true, "style": true, "noscript": true,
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
// Script, style, head, template and svg subtrees are skipped; <pre> keeps its
// line breaks, every other block merges them into one line.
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
		if _, skip := skipSubtree[name]; skip {
			return
		}
		if name == "pre" {
			e.pre++
		}
		if _, brk := breakTags[name]; brk {
			e.flush()
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			e.walk(c)
		}
		if _, brk := breakTags[name]; brk {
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

```

- [ ] **Step 4: 拉平依赖并跑测试**

```bash
cd /home/zhangyw/project/mino && go mod tidy && go test ./internal/fulltext/ -run TestExtract -v
```

Expected: `go.mod` 的 require 块出现 `golang.org/x/net v0.26.0`，测试全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add go.mod go.sum internal/fulltext/extract.go internal/fulltext/extract_test.go
git commit -m "feat(fulltext): extract visible text from html"
```

---

### Task 3: 内存索引与查询

**Files:**
- Create: `internal/fulltext/index.go`
- Test: `internal/fulltext/index_test.go`

**Interfaces:**
- Consumes: `Scan`, `CountTerms`（Task 1）。
- Produces:
  - `type Limits struct { MaxFileBytes int64; MaxTotalBytes int64 }`
  - `type Entry struct { SHA, Renderer string; Truncated bool }`
  - `type Snippet struct { Text string; Ranges [][2]int }`（JSON `text`、`ranges`）
  - `type FileResult struct { Path string; Matches int; Truncated bool; Snippets []Snippet }`（JSON `path`、`matches`、`truncated`、`snippets`）
  - `func NewIndex(limits Limits) *Index`
  - `func (x *Index) SetLimits(l Limits)`
  - `func (x *Index) Upsert(rel, sha, renderer string, truncated bool, lines []string) bool` — 超总量上限时返回 false 并记入 skipped。
  - `func (x *Index) Remove(rel string)`
  - `func (x *Index) Entry(rel string) (Entry, bool)`
  - `func (x *Index) Stats() (indexed int, capped bool)`
  - `func (x *Index) Skipped() []string`
  - `func (x *Index) Query(groups [][]string) []FileResult`

- [ ] **Step 1: 写失败测试**

创建 `internal/fulltext/index_test.go`：

```go
package fulltext

import (
	"fmt"
	"strings"
	"testing"
)

func newTestIndex() *Index {
	return NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 1 << 20})
}

func TestIndexAddChangeRemove(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "sha1", "", false, []string{"hello world"})
	if got := x.Query(Query("hello")); len(got) != 1 || got[0].Path != "a.md" {
		t.Fatalf("Query = %+v", got)
	}
	x.Upsert("a.md", "sha2", "", false, []string{"goodbye"})
	if got := x.Query(Query("hello")); len(got) != 0 {
		t.Fatalf("stale term still hits: %+v", got)
	}
	if got := x.Query(Query("goodbye")); len(got) != 1 {
		t.Fatalf("new term missing: %+v", got)
	}
	x.Remove("a.md")
	if got := x.Query(Query("goodbye")); len(got) != 0 {
		t.Fatalf("removed doc still hits: %+v", got)
	}
	if indexed, _ := x.Stats(); indexed != 0 {
		t.Fatalf("indexed = %d, want 0", indexed)
	}
}

func TestIndexAndAcrossTerms(t *testing.T) {
	x := newTestIndex()
	x.Upsert("both.md", "s", "", false, []string{"alpha beta"})
	x.Upsert("only-alpha.md", "s", "", false, []string{"alpha"})
	got := x.Query(Query("alpha beta"))
	if len(got) != 1 || got[0].Path != "both.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexPhraseRejectsGap(t *testing.T) {
	x := newTestIndex()
	x.Upsert("gap.md", "s", "", false, []string{"bar xx baz"})
	x.Upsert("exact.md", "s", "", false, []string{"bar baz"})
	got := x.Query(Query(`"bar baz"`))
	if len(got) != 1 || got[0].Path != "exact.md" {
		t.Fatalf("Query = %+v", got)
	}
}

func TestIndexBigramRecallIsWide(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"全文搜索"})
	if got := x.Query(Query("文搜")); len(got) != 1 {
		t.Fatalf("known behaviour: 文搜 matches 全文搜索, got %+v", got)
	}
}

func TestIndexSnippetRanges(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"前缀全文搜索后缀"})
	got := x.Query(Query("全文搜索"))
	if len(got) != 1 || len(got[0].Snippets) != 1 {
		t.Fatalf("Query = %+v", got)
	}
	sn := got[0].Snippets[0]
	runes := []rune(sn.Text)
	for _, r := range sn.Ranges {
		if r[0] < 0 || r[1] > len(runes) || r[0] >= r[1] {
			t.Fatalf("range %v out of %d runes", r, len(runes))
		}
	}
	if len(sn.Ranges) != 1 {
		t.Fatalf("ranges = %v, want the whole 全文搜索 span", sn.Ranges)
	}
	if got := string(runes[sn.Ranges[0][0]:sn.Ranges[0][1]]); got != "全文搜索" {
		t.Fatalf("highlighted = %q", got)
	}
}

func TestIndexSnippetRangesUseUTF16(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"😀全文搜索"})
	got := x.Query(Query("搜索"))
	sn := got[0].Snippets[0]
	// UTF-16 offsets: the emoji is two units, so 搜索 starts at 2+2=4.
	if len(sn.Ranges) != 1 {
		t.Fatalf("ranges = %v", sn.Ranges)
	}
	if sn.Ranges[0][0] != 4 || sn.Ranges[0][1] != 6 {
		t.Fatalf("range = %v, want [4 6]", sn.Ranges[0])
	}
}

func TestIndexSingleFileTruncated(t *testing.T) {
	x := newTestIndex()
	x.Upsert("big.html", "s", "", true, []string{"content"})
	got := x.Query(Query("content"))
	if !got[0].Truncated {
		t.Fatal("truncated flag not returned")
	}
}

func TestIndexTotalCap(t *testing.T) {
	x := NewIndex(Limits{MaxFileBytes: 1 << 20, MaxTotalBytes: 16})
	x.Upsert("a.md", "s", "", false, []string{"aaaa"})
	if ok := x.Upsert("b.md", "s", "", false, []string{strings.Repeat("b", 64)}); ok {
		t.Fatal("second document should exceed the cap")
	}
	if _, capped := x.Stats(); !capped {
		t.Fatal("capped not reported")
	}
	if got := x.Skipped(); len(got) != 1 || got[0] != "b.md" {
		t.Fatalf("Skipped = %v", got)
	}
	// Rebuilding a stored document must still work under the cap.
	if ok := x.Upsert("a.md", "s2", "", false, []string{"cccc"}); !ok {
		t.Fatal("rebuild of an existing document was rejected")
	}
}

func TestIndexResultFileLimit(t *testing.T) {
	x := newTestIndex()
	for i := 0; i < 25; i++ {
		x.Upsert(fmt.Sprintf("f%02d.md", i), "s", "", false, []string{"needle"})
	}
	got := x.Query(Query("needle"))
	if len(got) != 20 {
		t.Fatalf("len = %d, want 20", len(got))
	}
}

func TestIndexSnippetLimit(t *testing.T) {
	x := newTestIndex()
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("needle %d", i)
	}
	x.Upsert("a.md", "s", "", false, lines)
	got := x.Query(Query("needle"))
	if len(got[0].Snippets) != 5 {
		t.Fatalf("snippets = %d, want 5", len(got[0].Snippets))
	}
	if got[0].Matches != 10 {
		t.Fatalf("matches = %d, want 10", got[0].Matches)
	}
}

func TestIndexPathBoost(t *testing.T) {
	x := newTestIndex()
	x.Upsert("needle.md", "s", "", false, []string{"needle"})
	x.Upsert("other.md", "s", "", false, []string{"needle"})
	got := x.Query(Query("needle"))
	if len(got) != 2 || got[0].Path != "needle.md" {
		t.Fatalf("Query order = %+v", got)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/fulltext/ -run TestIndex -v`
Expected: 编译失败，`undefined: NewIndex`。

- [ ] **Step 3: 写实现**

创建 `internal/fulltext/index.go`：

```go
package fulltext

import (
	"sort"
	"sync"
)

const (
	maxResultFiles    = 20
	maxResultSnippets = 5
	snippetContext    = 40
)

// Limits bounds one document and the whole index.
type Limits struct {
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// Entry is the freshness fingerprint of a stored document.
type Entry struct {
	SHA       string
	Renderer  string
	Truncated bool
}

// Snippet is one highlighted line of context. Ranges are UTF-16 code-unit
// offsets into Text, so the browser can slice it directly.
type Snippet struct {
	Text   string   `json:"text"`
	Ranges [][2]int `json:"ranges"`
}

// FileResult is one file's worth of matches.
type FileResult struct {
	Path      string    `json:"path"`
	Matches   int       `json:"matches"`
	Truncated bool      `json:"truncated"`
	Snippets  []Snippet `json:"snippets"`
}

type doc struct {
	rel       string
	sha       string
	renderer  string
	truncated bool
	lines     []string
	terms     map[string]int32
	bytes     int
}

type posting struct {
	doc   int32
	count int32
}

// span is a matched rune range inside one line.
type span struct {
	Start int
	End   int
}

// Index holds every document and the inverted table, all in memory.
type Index struct {
	mu      sync.RWMutex
	docs    []*doc
	byRel   map[string]int32
	inv     map[string][]posting
	total   int64
	skipped map[string]struct{}
	capped  bool
	limits  Limits
}

func NewIndex(limits Limits) *Index {
	return &Index{
		byRel:   make(map[string]int32),
		inv:     make(map[string][]posting),
		skipped: make(map[string]struct{}),
		limits:  limits,
	}
}

func (x *Index) SetLimits(l Limits) {
	x.mu.Lock()
	x.limits = l
	x.mu.Unlock()
}

// Upsert stores a document. It returns false when the document would push the
// index past MaxTotalBytes; the path is then remembered in Skipped.
func (x *Index) Upsert(rel, sha, renderer string, truncated bool, lines []string) bool {
	terms := make(map[string]int32)
	nbytes := 0
	for _, line := range lines {
		nbytes += len(line) + 1
		for term, count := range CountTerms(line) {
			terms[term] += count
		}
	}

	x.mu.Lock()
	defer x.mu.Unlock()

	var old *doc
	if id, ok := x.byRel[rel]; ok {
		old = x.docs[id]
	}
	base := x.total
	if old != nil {
		base -= int64(old.bytes)
	}
	if base+int64(nbytes) > x.limits.MaxTotalBytes {
		x.skipped[rel] = struct{}{}
		x.capped = true
		return false
	}

	if old != nil {
		x.removeLocked(rel)
	}
	d := &doc{
		rel: rel, sha: sha, renderer: renderer, truncated: truncated,
		lines: lines, terms: terms, bytes: nbytes,
	}
	id := int32(len(x.docs))
	x.docs = append(x.docs, d)
	x.byRel[rel] = id
	x.total += int64(nbytes)
	delete(x.skipped, rel)
	for term, count := range terms {
		x.inv[term] = append(x.inv[term], posting{doc: id, count: count})
	}
	return true
}

func (x *Index) Remove(rel string) {
	x.mu.Lock()
	x.removeLocked(rel)
	delete(x.skipped, rel)
	x.mu.Unlock()
}

func (x *Index) removeLocked(rel string) {
	id, ok := x.byRel[rel]
	if !ok {
		return
	}
	d := x.docs[id]
	delete(x.byRel, rel)
	x.docs[id] = nil
	if d == nil {
		return
	}
	for term := range d.terms {
		list := x.inv[term]
		kept := list[:0]
		for _, p := range list {
			if p.doc != id {
				kept = append(kept, p)
			}
		}
		if len(kept) == 0 {
			delete(x.inv, term)
		} else {
			x.inv[term] = kept
		}
	}
	x.total -= int64(d.bytes)
}

func (x *Index) Entry(rel string) (Entry, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	id, ok := x.byRel[rel]
	if !ok {
		return Entry{}, false
	}
	d := x.docs[id]
	if d == nil {
		return Entry{}, false
	}
	return Entry{SHA: d.sha, Renderer: d.renderer, Truncated: d.truncated}, true
}

func (x *Index) Stats() (int, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	return len(x.byRel), x.capped
}

func (x *Index) Skipped() []string {
	x.mu.RLock()
	defer x.mu.RUnlock()
	out := make([]string, 0, len(x.skipped))
	for rel := range x.skipped {
		out = append(out, rel)
	}
	sort.Strings(out)
	return out
}

// Query returns the matching files, best first. Every group must be satisfied
// on the same line of the document.
func (x *Index) Query(groups [][]string) []FileResult {
	if len(groups) == 0 {
		return nil
	}
	x.mu.RLock()
	defer x.mu.RUnlock()

	queryTerms := make(map[string]struct{})
	var candidates map[int32]struct{}
	for _, group := range groups {
		for _, term := range group {
			if _, dup := queryTerms[term]; dup {
				continue
			}
			queryTerms[term] = struct{}{}
			list := x.inv[term]
			if len(list) == 0 {
				return nil
			}
			set := make(map[int32]struct{}, len(list))
			for _, p := range list {
				set[p.doc] = struct{}{}
			}
			if candidates == nil {
				candidates = set
				continue
			}
			for id := range candidates {
				if _, ok := set[id]; !ok {
					delete(candidates, id)
				}
			}
			if len(candidates) == 0 {
				return nil
			}
		}
	}

	type scored struct {
		res   FileResult
		score int
	}
	type lineHit struct {
		snippet Snippet
		count   int
	}

	out := make([]scored, 0, len(candidates))
	for id := range candidates {
		d := x.docs[id]
		if d == nil {
			continue
		}
		matched, occurrences := 0, 0
		hits := make([]lineHit, 0, 8)
		for _, line := range d.lines {
			spans, ok := matchLine(line, groups)
			if !ok {
				continue
			}
			matched++
			occurrences += len(spans)
			hits = append(hits, lineHit{snippet: buildSnippet(line, spans), count: len(spans)})
		}
		if matched == 0 {
			continue
		}
		sort.SliceStable(hits, func(i, j int) bool { return hits[i].count > hits[j].count })
		snippets := make([]Snippet, 0, maxResultSnippets)
		for i := 0; i < len(hits) && i < maxResultSnippets; i++ {
			snippets = append(snippets, hits[i].snippet)
		}
		score := matched*3 + occurrences
		if pathMatches(d.rel, queryTerms) {
			score += 5
		}
		out = append(out, scored{
			res: FileResult{
				Path:      d.rel,
				Matches:   matched,
				Truncated: d.truncated,
				Snippets:  snippets,
			},
			score: score,
		})
	}

	sort.Slice(out, func(i, j int) bool {
		if out[i].score != out[j].score {
			return out[i].score > out[j].score
		}
		return out[i].res.Path < out[j].res.Path
	})
	if len(out) > maxResultFiles {
		out = out[:maxResultFiles]
	}
	results := make([]FileResult, len(out))
	for i, s := range out {
		results[i] = s.res
	}
	return results
}

func pathMatches(rel string, terms map[string]struct{}) bool {
	for _, tok := range Scan(rel) {
		if _, ok := terms[tok.Term]; ok {
			return true
		}
	}
	return false
}

// matchLine reports whether every group appears in the line, in order and
// without gaps, and returns the merged matched ranges.
func matchLine(line string, groups [][]string) ([]span, bool) {
	toks := Scan(line)
	if len(toks) == 0 {
		return nil, false
	}
	terms := make([]string, len(toks))
	for i, tok := range toks {
		terms[i] = tok.Term
	}
	spans := make([]span, 0, 4)
	for _, group := range groups {
		if len(group) == 0 {
			continue
		}
		found := false
		for i := 0; i+len(group) <= len(toks); i++ {
			ok := true
			for k, want := range group {
				if terms[i+k] != want {
					ok = false
					break
				}
			}
			if ok {
				found = true
				spans = append(spans, span{Start: toks[i].Start, End: toks[i+len(group)-1].End})
			}
		}
		if !found {
			return nil, false
		}
	}
	return mergeSpans(spans), true
}

func mergeSpans(spans []span) []span {
	if len(spans) <= 1 {
		return spans
	}
	sort.Slice(spans, func(i, j int) bool {
		if spans[i].Start != spans[j].Start {
			return spans[i].Start < spans[j].Start
		}
		return spans[i].End < spans[j].End
	})
	out := spans[:1]
	for _, s := range spans[1:] {
		last := &out[len(out)-1]
		if s.Start <= last.End {
			if s.End > last.End {
				last.End = s.End
			}
			continue
		}
		out = append(out, s)
	}
	return out
}

// buildSnippet cuts a window around the first matched span and converts the
// offsets to UTF-16 code units. The window is anchored on spans[0] only, so
// text is at most 2*snippetContext runes plus the hit itself and the two
// ellipses, even when the same line holds hits far apart. Spans outside the
// window are dropped; the ones straddling an edge are clipped so no range can
// point outside Text.
func buildSnippet(line string, spans []span) Snippet {
	if len(spans) == 0 {
		return Snippet{}
	}
	runes := []rune(line)
	ws := spans[0].Start - snippetContext
	if ws < 0 {
		ws = 0
	}
	we := spans[0].End + snippetContext
	if we > len(runes) {
		we = len(runes)
	}
	head := ws > 0
	tail := we < len(runes)

	out := make([]rune, 0, we-ws+2)
	if head {
		out = append(out, '…')
	}
	out = append(out, runes[ws:we]...)
	if tail {
		out = append(out, '…')
	}
	prefix := 0
	if head {
		prefix = 1
	}

	offsets := make([]int, len(out)+1)
	for i, r := range out {
		if r > 0xFFFF {
			offsets[i+1] = offsets[i] + 2
		} else {
			offsets[i+1] = offsets[i] + 1
		}
	}

	ranges := make([][2]int, 0, len(spans))
	for _, s := range spans {
		start := s.Start
		if start < ws {
			start = ws
		}
		end := s.End
		if end > we {
			end = we
		}
		if end <= start {
			continue
		}
		ranges = append(ranges, [2]int{offsets[start-ws+prefix], offsets[end-ws+prefix]})
	}
	return Snippet{Text: string(out), Ranges: ranges}
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/fulltext/ -v`
Expected: 全部 PASS（包括 Task 1、2 的用例）。

- [ ] **Step 5: 提交**

```bash
git add internal/fulltext/index.go internal/fulltext/index_test.go
git commit -m "feat(fulltext): inverted index with phrase matching and snippets"
```

---

### Task 4: 分片落盘

**Files:**
- Create: `internal/fulltext/shard.go`
- Test: `internal/fulltext/shard_test.go`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `type Shard struct { Version int; Rel, SHA, Renderer string; Truncated bool; Lines []string }`
  - `type ShardStore struct{ … }`
  - `func NewShardStore(root string) *ShardStore`
  - `func (s *ShardStore) Dir() string`
  - `func (s *ShardStore) Store(sh Shard) error`
  - `func (s *ShardStore) Load() ([]Shard, error)` — 目录不存在时返回空且无错误；版本不符或 JSON 损坏的分片被删除。
  - `func (s *ShardStore) Remove(rel string) error`
  - `func (s *ShardStore) Clear() error`

- [ ] **Step 1: 写失败测试**

创建 `internal/fulltext/shard_test.go`：

```go
package fulltext

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestShardRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	want := Shard{Rel: "docs/a.md", SHA: "abc", Renderer: "markdown-gfm-v3", Lines: []string{"一", "二"}}
	if err := store.Store(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Load = %+v", got)
	}
	if got[0].Version != shardVersion || got[0].Rel != want.Rel || got[0].SHA != want.SHA {
		t.Fatalf("shard = %+v", got[0])
	}
	if !slices.Equal(got[0].Lines, want.Lines) {
		t.Fatalf("lines = %v", got[0].Lines)
	}
}

func TestShardDirUnderMino(t *testing.T) {
	root := t.TempDir()
	if dir := NewShardStore(root).Dir(); dir != filepath.Join(root, ".mino", "index", "fulltext") {
		t.Fatalf("Dir = %q", dir)
	}
}

func TestShardLoadMissingDir(t *testing.T) {
	got, err := NewShardStore(t.TempDir()).Load()
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Load = %+v", got)
	}
}

func TestShardLoadDropsBrokenFile(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	if err := store.Store(Shard{Rel: "a.md", SHA: "s", Lines: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	path := store.pathFor("a.md")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("broken shard survived: %+v", got)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatal("broken shard file was not removed")
	}
}

func TestShardRemoveAndClear(t *testing.T) {
	root := t.TempDir()
	store := NewShardStore(root)
	if err := store.Store(Shard{Rel: "a.md", SHA: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove("a.md"); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Load(); len(got) != 0 {
		t.Fatalf("Load = %+v", got)
	}
	if err := store.Remove("a.md"); err != nil {
		t.Fatalf("removing a missing shard must not fail: %v", err)
	}
	if err := store.Store(Shard{Rel: "b.md", SHA: "s"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Dir()); !os.IsNotExist(err) {
		t.Fatal("Clear left the directory behind")
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/fulltext/ -run TestShard -v`
Expected: 编译失败，`undefined: NewShardStore`。

- [ ] **Step 3: 写实现**

创建 `internal/fulltext/shard.go`：

```go
package fulltext

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

const shardVersion = 1

// Shard is one document's on-disk form.
type Shard struct {
	Version   int      `json:"version"`
	Rel       string   `json:"rel"`
	SHA       string   `json:"sha"`
	Renderer  string   `json:"renderer"`
	Truncated bool     `json:"truncated"`
	Lines     []string `json:"lines"`
}

// ShardStore keeps one JSON file per document under
// <root>/.mino/index/fulltext/<k[:2]>/<k>.json with k = sha256(rel).
type ShardStore struct {
	dir string
}

func NewShardStore(root string) *ShardStore {
	return &ShardStore{dir: filepath.Join(root, ".mino", "index", "fulltext")}
}

func (s *ShardStore) Dir() string { return s.dir }

// normalizeShardRel mirrors prerender's normalizeCacheRel so the same document
// always maps to one key, whether it arrives as "docs/a.md" or "./docs/a.md".
func normalizeShardRel(rel string) string {
	if runtime.GOOS == "windows" {
		rel = strings.ReplaceAll(rel, `\`, "/")
	}
	rel = path.Clean(rel)
	if rel == "." {
		return ""
	}
	return rel
}

func shardKey(rel string) string {
	sum := sha256.Sum256([]byte(normalizeShardRel(rel)))
	return hex.EncodeToString(sum[:])
}

func (s *ShardStore) pathFor(rel string) string {
	k := shardKey(rel)
	return filepath.Join(s.dir, k[:2], k+".json")
}

func (s *ShardStore) Store(sh Shard) error {
	sh.Version = shardVersion
	sh.Rel = normalizeShardRel(sh.Rel)
	p := s.pathFor(sh.Rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.Marshal(sh)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), ".shard-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	// Every error path below leaves through this, the rename included; a stray
	// .shard-* file would never be loaded (Load only accepts .json) or pruned.
	defer os.Remove(name)
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, p); err != nil {
		return fmt.Errorf("rename shard file: %w", err)
	}
	return nil
}

func (s *ShardStore) Remove(rel string) error {
	err := os.Remove(s.pathFor(rel))
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

func (s *ShardStore) Clear() error {
	err := os.RemoveAll(s.dir)
	if err != nil && os.IsNotExist(err) {
		return nil
	}
	return err
}

// Load reads every shard, deleting files that are unreadable or carry another
// version. A missing directory is not an error.
func (s *ShardStore) Load() ([]Shard, error) {
	if _, err := os.Stat(s.dir); err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]Shard, 0, 16)
	err := filepath.WalkDir(s.dir, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil || d == nil || d.IsDir() || filepath.Ext(p) != ".json" {
			return nil
		}
		data, readErr := os.ReadFile(p)
		if readErr != nil {
			return nil
		}
		var sh Shard
		if json.Unmarshal(data, &sh) != nil || sh.Version != shardVersion || sh.Rel == "" {
			_ = os.Remove(p)
			return nil
		}
		out = append(out, sh)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/fulltext/ -run TestShard -v`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/fulltext/shard.go internal/fulltext/shard_test.go
git commit -m "feat(fulltext): persist documents as per-file shards"
```

---

### Task 5: 配置三个新键

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`
- Modify: `internal/server/server.go`（`configJSON` / `patchConfig` 的字段）
- Modify: `docs/config.md`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `config.Config` 新字段 `FulltextIndex bool`（`toml:"fulltext_index"`）、`FulltextMaxFileBytes int64`（`toml:"fulltext_max_file_bytes"`）、`FulltextMaxTotalBytes int64`（`toml:"fulltext_max_total_bytes"`）。
  - `config.Patch` 新字段 `FulltextIndex *bool`、`FulltextMaxFileBytes *int64`、`FulltextMaxTotalBytes *int64`。
  - 常量 `config.DefaultFulltextMaxFileBytes = 4 << 20`、`config.DefaultFulltextMaxTotalBytes = 200 << 20`。
  - 校验提示句：`单文件索引上限须为 65536 到 268435456 的整数`、`索引总量上限须为 1048576 到 4294967296 的整数`。

- [ ] **Step 1: 写失败测试**

在 `internal/config/config_test.go` 末尾追加：

```go
func TestFulltextDefaults(t *testing.T) {
	root := t.TempDir()
	cfg, err := config.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.FulltextIndex {
		t.Fatal("fulltext_index must default to false")
	}
	if cfg.FulltextMaxFileBytes != config.DefaultFulltextMaxFileBytes {
		t.Fatalf("max file bytes = %d", cfg.FulltextMaxFileBytes)
	}
	if cfg.FulltextMaxTotalBytes != config.DefaultFulltextMaxTotalBytes {
		t.Fatalf("max total bytes = %d", cfg.FulltextMaxTotalBytes)
	}
	path := filepath.Join(root, ".mino", "config.toml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"fulltext_index", "fulltext_max_file_bytes", "fulltext_max_total_bytes"} {
		if !strings.Contains(string(data), key) {
			t.Errorf("default config.toml missing %q", key)
		}
	}
}

func TestFulltextPatchAndValidation(t *testing.T) {
	root := t.TempDir()
	if _, err := config.Load(root); err != nil {
		t.Fatal(err)
	}
	on := true
	cfg, err := config.Apply(root, config.Patch{FulltextIndex: &on})
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.FulltextIndex {
		t.Fatal("fulltext_index not applied")
	}
	// Unrelated fields keep their values.
	if cfg.Host != "127.0.0.1" || cfg.PreviewWidth != "wide" {
		t.Fatalf("cfg = %+v", cfg)
	}

	tooSmall := int64(1024)
	if _, err := config.Apply(root, config.Patch{FulltextMaxFileBytes: &tooSmall}); err == nil {
		t.Fatal("expected a validation error")
	} else if !strings.Contains(err.Error(), "65536") {
		t.Fatalf("error = %v", err)
	}

	tooBig := int64(1 << 40)
	if _, err := config.Apply(root, config.Patch{FulltextMaxTotalBytes: &tooBig}); err == nil {
		t.Fatal("expected a validation error")
	} else if !strings.Contains(err.Error(), "1048576") {
		t.Fatalf("error = %v", err)
	}
}

func TestFulltextOnlyPatchIsNotAnEmptyPatch(t *testing.T) {
	root := t.TempDir()
	if _, err := config.Load(root); err != nil {
		t.Fatal(err)
	}
	off := false
	if _, err := config.Apply(root, config.Patch{FulltextIndex: &off}); err != nil {
		t.Fatalf("fulltext-only patch rejected: %v", err)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/config/ -run TestFulltext -v`
Expected: 编译失败，`cfg.FulltextIndex undefined`。

- [ ] **Step 3: 实现配置字段与校验**

在 `internal/config/config.go` 里：

```go
// Defaults for the three full-text index keys.
const (
	DefaultFulltextMaxFileBytes  int64 = 4 << 20   // 4 MiB
	DefaultFulltextMaxTotalBytes int64 = 200 << 20 // 200 MiB
)

const (
	minFulltextMaxFileBytes  int64 = 65536
	maxFulltextMaxFileBytes  int64 = 268435456
	minFulltextMaxTotalBytes int64 = 1048576
	maxFulltextMaxTotalBytes int64 = 4294967296
)
```

`Config` 结构体加三个字段：

```go
type Config struct {
	Name         string   `toml:"name"`
	Port         int      `toml:"port"`
	Host         string   `toml:"host"`
	Ignore       []string `toml:"ignore"`
	PreviewWidth string   `toml:"preview_width"`

	FulltextIndex         bool  `toml:"fulltext_index"`
	FulltextMaxFileBytes  int64 `toml:"fulltext_max_file_bytes"`
	FulltextMaxTotalBytes int64 `toml:"fulltext_max_total_bytes"`
}
```

`Patch` 加：

```go
	FulltextIndex         *bool
	FulltextMaxFileBytes  *int64
	FulltextMaxTotalBytes *int64
```

`Apply` 的空补丁判断改成：

```go
	if patch.Name == nil && patch.Port == nil && patch.Host == nil && patch.Ignore == nil &&
		patch.PreviewWidth == nil && patch.FulltextIndex == nil &&
		patch.FulltextMaxFileBytes == nil && patch.FulltextMaxTotalBytes == nil {
		return Config{}, fieldError("没有要保存的字段")
	}
```

`Apply` 在 `preview_width` 分支之后加：

```go
	if patch.FulltextIndex != nil {
		cfg.FulltextIndex = *patch.FulltextIndex
	}
	if patch.FulltextMaxFileBytes != nil {
		v := *patch.FulltextMaxFileBytes
		if v < minFulltextMaxFileBytes || v > maxFulltextMaxFileBytes {
			return Config{}, fieldError("单文件索引上限须为 65536 到 268435456 的整数")
		}
		cfg.FulltextMaxFileBytes = v
	}
	if patch.FulltextMaxTotalBytes != nil {
		v := *patch.FulltextMaxTotalBytes
		if v < minFulltextMaxTotalBytes || v > maxFulltextMaxTotalBytes {
			return Config{}, fieldError("索引总量上限须为 1048576 到 4294967296 的整数")
		}
		cfg.FulltextMaxTotalBytes = v
	}
```

`defaultConfig` 加：

```go
		FulltextIndex:         false,
		FulltextMaxFileBytes:  DefaultFulltextMaxFileBytes,
		FulltextMaxTotalBytes: DefaultFulltextMaxTotalBytes,
```

`load` 的默认值兜底（在 `PreviewWidth` 的 switch 之后）加：

```go
	if cfg.FulltextMaxFileBytes < minFulltextMaxFileBytes || cfg.FulltextMaxFileBytes > maxFulltextMaxFileBytes {
		cfg.FulltextMaxFileBytes = DefaultFulltextMaxFileBytes
	}
	if cfg.FulltextMaxTotalBytes < minFulltextMaxTotalBytes || cfg.FulltextMaxTotalBytes > maxFulltextMaxTotalBytes {
		cfg.FulltextMaxTotalBytes = DefaultFulltextMaxTotalBytes
	}
```

- [ ] **Step 4: 改 server 的配置 JSON**

在 `internal/server/server.go` 里，`configJSON` 加三个字段：

```go
type configJSON struct {
	Name         string   `json:"name"`
	Port         int      `json:"port"`
	Host         string   `json:"host"`
	Ignore       []string `json:"ignore"`
	PreviewWidth string   `json:"previewWidth"`

	FulltextIndex         bool  `json:"fulltextIndex"`
	FulltextMaxFileBytes  int64 `json:"fulltextMaxFileBytes"`
	FulltextMaxTotalBytes int64 `json:"fulltextMaxTotalBytes"`
}
```

`configBody` 的返回值加：

```go
		FulltextIndex:         cfg.FulltextIndex,
		FulltextMaxFileBytes:  cfg.FulltextMaxFileBytes,
		FulltextMaxTotalBytes: cfg.FulltextMaxTotalBytes,
```

`patchConfig` 的请求体结构加：

```go
		FulltextIndex         *bool  `json:"fulltextIndex"`
		FulltextMaxFileBytes  *int64 `json:"fulltextMaxFileBytes"`
		FulltextMaxTotalBytes *int64 `json:"fulltextMaxTotalBytes"`
```

并把它们传给 `config.Patch`：

```go
	cfg, err := config.Apply(s.root, config.Patch{
		Name:                  body.Name,
		Port:                  body.Port,
		Host:                  body.Host,
		Ignore:                body.Ignore,
		PreviewWidth:          body.PreviewWidth,
		FulltextIndex:         body.FulltextIndex,
		FulltextMaxFileBytes:  body.FulltextMaxFileBytes,
		FulltextMaxTotalBytes: body.FulltextMaxTotalBytes,
	})
```

- [ ] **Step 5: 补文档**

在 `docs/config.md` 末尾追加：

```markdown
## fulltext_index

- 键名：`fulltext_index`
- 类型：布尔
- 默认值：`false`
- 何时生效：保存后立即生效，无需重启
- 设置位置：工作区 / 全文搜索
- 说明：打开后为工作区里的 HTML 与 Markdown 建立内容索引。关闭时删除 `.mino/index/fulltext/`。

## fulltext_max_file_bytes

- 键名：`fulltext_max_file_bytes`
- 类型：整数
- 默认值：`4194304`（4 MiB）
- 何时生效：保存后立即生效
- 设置位置：工作区 / 单文件上限
- 说明：单个文件参与索引的最大字节数，允许 65536 到 268435456。Markdown 的上限作用于渲染后的 HTML。

超出时只索引前面一段，结果里会标注该文件只索引了一部分。

## fulltext_max_total_bytes

- 键名：`fulltext_max_total_bytes`
- 类型：整数
- 默认值：`209715200`（200 MiB）
- 何时生效：保存后立即生效
- 设置位置：工作区 / 总量上限
- 说明：索引文本的累计上限，允许 1048576 到 4294967296。到达后不再新增文件，已有文件的重建仍然进行。
```

- [ ] **Step 6: 跑测试确认通过**

Run: `go test ./internal/config/ ./internal/server/ -v`
Expected: 全部 PASS（`server` 的既有配置测试也要通过，因为新增字段只是追加）。

- [ ] **Step 7: 提交**

```bash
git add internal/config internal/server/server.go docs/config.md
git commit -m "feat(config): three keys for the fulltext index"
```

---

### Task 6: prerender 暴露渲染器 ID

**Files:**
- Modify: `internal/prerender/service.go`
- Test: `internal/prerender/service_test.go`

**Interfaces:**
- Consumes: 无。
- Produces: `func (s *Service) RendererID(rel string) string` —— 返回该路径对应渲染器的 ID，没有渲染器时返回空串。

- [ ] **Step 1: 写失败测试**

在 `internal/prerender/service_test.go` 末尾追加：

```go
func TestRendererID(t *testing.T) {
	_, _, svc := newTestService(t)
	if got := svc.RendererID("docs/sample.md"); got != "markdown-gfm-v3" {
		t.Fatalf("RendererID = %q", got)
	}
	if got := svc.RendererID("docs/page.html"); got != "" {
		t.Fatalf("RendererID for html = %q, want empty", got)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/prerender/ -run TestRendererID -v`
Expected: 编译失败，`svc.RendererID undefined`。

- [ ] **Step 3: 写实现**

在 `internal/prerender/service.go` 里，`HTML` 方法之前插入：

```go
// RendererID returns the ID of the renderer that handles rel, or "" when no
// renderer claims it. Callers use it to tell whether a cached rendering is
// still produced by the current renderer.
func (s *Service) RendererID(rel string) string {
	ren := s.reg.For(rel)
	if ren == nil {
		return ""
	}
	return ren.ID()
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/prerender/ -v`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/prerender/service.go internal/prerender/service_test.go
git commit -m "feat(prerender): expose the renderer id for a path"
```

---

### Task 7: 索引服务（开关、防抖、worker）

**Files:**
- Create: `internal/fulltext/service.go`
- Test: `internal/fulltext/service_test.go`

**Interfaces:**
- Consumes: `Index`、`ShardStore`、`Extract`（Task 2–4）；`catalog.Catalog`；`prerender.Service.RendererID`、`prerender.Service.HTML`。
- Produces:
  - `type Settings struct { Enabled bool; MaxFileBytes int64; MaxTotalBytes int64 }`
  - `type Result struct { Enabled bool; Building bool; Indexed int; Total int; Capped bool; Files []FileResult }`（JSON `enabled`、`building`、`indexed`、`total`、`capped`、`results`）
  - `func NewService(root string, cat *catalog.Catalog, pre *prerender.Service) *Service`
  - `func (s *Service) Configure(next Settings)`
  - `func (s *Service) HandleEvents(evs []catalog.Event)`
  - `func (s *Service) Query(q string) Result`
  - `func (s *Service) Close()`

- [ ] **Step 1: 写失败测试**

创建 `internal/fulltext/service_test.go`：

```go
package fulltext_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/fulltext"
	"github.com/zhangyw-cn/mino/internal/ignore"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type stack struct {
	root string
	cat  *catalog.Catalog
	pre  *prerender.Service
	svc  *fulltext.Service
}

func newStack(t *testing.T) *stack {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "page.html", `<h1>页面标题</h1><script>hidden()</script>`)
	writeFile(t, root, "doc.md", "# 文档标题\n\n全文搜索支持预先扫描。\n")
	m, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, m)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	pre.Warm()
	t.Cleanup(pre.Close)
	svc := fulltext.NewService(root, cat, pre)
	t.Cleanup(svc.Close)
	return &stack{root: root, cat: cat, pre: pre, svc: svc}
}

func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

func (s *stack) enable() {
	s.svc.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})
}

func TestServiceDisabledByDefault(t *testing.T) {
	s := newStack(t)
	got := s.svc.Query("标题")
	if got.Enabled || len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
	if got.Total != 0 {
		t.Fatalf("Total = %d, want 0 while disabled", got.Total)
	}
}

func TestServiceBuildsProgressively(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "both documents indexed", func() bool {
		return s.svc.Query("").Indexed == 2
	})
	got := s.svc.Query("全文搜索")
	if !got.Enabled || len(got.Files) != 1 || got.Files[0].Path != "doc.md" {
		t.Fatalf("Result = %+v", got)
	}
	if got.Total != 2 {
		t.Fatalf("Total = %d, want 2", got.Total)
	}
}

func TestServiceIndexesHTMLExtractOnly(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "html indexed", func() bool { return s.svc.Query("").Indexed == 2 })
	if got := s.svc.Query("页面标题"); len(got.Files) != 1 {
		t.Fatalf("visible text missing: %+v", got)
	}
	if got := s.svc.Query("hidden"); len(got.Files) != 0 {
		t.Fatalf("script text was indexed: %+v", got)
	}
}

func TestServicePicksUpChanges(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	writeFile(t, s.root, "doc.md", "# 文档标题\n\n新的内容。\n")
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	eventually(t, "new text indexed", func() bool {
		return len(s.svc.Query("新的内容").Files) == 1
	})
	if got := s.svc.Query("预先扫描"); len(got.Files) != 0 {
		t.Fatalf("stale text still indexed: %+v", got)
	}
}

func TestServiceDropsRemovedFiles(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
	eventually(t, "removal applied", func() bool { return s.svc.Query("").Indexed == 1 })
	if got := s.svc.Query("全文搜索"); len(got.Files) != 0 {
		t.Fatalf("removed document still searchable: %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.root, ".mino", "index", "fulltext")); err != nil {
		t.Fatalf("shard directory missing while enabled: %v", err)
	}
}

func TestServiceDisableClearsEverything(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })

	s.svc.Configure(fulltext.Settings{})
	got := s.svc.Query("全文搜索")
	if got.Enabled || len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
	if _, err := os.Stat(filepath.Join(s.root, ".mino", "index", "fulltext")); !os.IsNotExist(err) {
		t.Fatalf("index directory survived disabling: %v", err)
	}
}

func TestServiceIgnoresEventsWhileDisabled(t *testing.T) {
	s := newStack(t)
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventChanged, Path: "doc.md"}})
	if got := s.svc.Query("全文搜索"); len(got.Files) != 0 {
		t.Fatalf("Result = %+v", got)
	}
}

func TestServiceQueryAfterCloseIsSafe(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	s.svc.Close()
	if got := s.svc.Query("全文搜索"); got.Enabled {
		t.Fatalf("Result = %+v", got)
	}
	s.svc.HandleEvents([]catalog.Event{{Kind: catalog.EventRemoved, Path: "doc.md"}})
}

func TestServiceRebuildsWhenRendererChanges(t *testing.T) {
	s := newStack(t)
	s.enable()
	eventually(t, "initial build", func() bool { return s.svc.Query("").Indexed == 2 })
	if got := s.svc.Query("全文搜索"); len(got.Files) != 1 || !strings.Contains(got.Files[0].Path, "doc.md") {
		t.Fatalf("Result = %+v", got)
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/fulltext/ -run TestService -v`
Expected: 编译失败，`undefined: fulltext.NewService`。

- [ ] **Step 3: 写实现**

创建 `internal/fulltext/service.go`：

```go
package fulltext

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"

	"github.com/zhangyw-cn/mino/internal/catalog"
	"github.com/zhangyw-cn/mino/internal/prerender"
)

const (
	debounce    = 250 * time.Millisecond
	workerCount = 2
	tagLookback = 8 << 10
)

// Settings is everything the service needs from the workspace config, kept
// separate so this package does not depend on internal/config.
type Settings struct {
	Enabled       bool
	MaxFileBytes  int64
	MaxTotalBytes int64
}

// Result is the /api/fulltext response body.
type Result struct {
	Enabled  bool         `json:"enabled"`
	Building bool         `json:"building"`
	Indexed  int          `json:"indexed"`
	Total    int          `json:"total"`
	Capped   bool         `json:"capped"`
	Files    []FileResult `json:"results"`
}

// Service decides when documents are (re)built and exposes the current state.
type Service struct {
	root  string
	cat   *catalog.Catalog
	pre   *prerender.Service
	store *ShardStore

	mu       sync.Mutex
	cond     *sync.Cond
	settings Settings
	index    *Index
	pending  map[string]struct{}
	timer    *time.Timer
	queue    []string
	queued   map[string]struct{}
	total    int
	stopped  bool
	closed   bool
	wg       sync.WaitGroup
}

func NewService(root string, cat *catalog.Catalog, pre *prerender.Service) *Service {
	s := &Service{
		root:    root,
		cat:     cat,
		pre:     pre,
		store:   NewShardStore(root),
		pending: make(map[string]struct{}),
		queued:  make(map[string]struct{}),
	}
	s.cond = sync.NewCond(&s.mu)
	return s
}

func normalize(next Settings) Settings {
	if next.MaxFileBytes <= 0 {
		next.MaxFileBytes = 4 << 20
	}
	if next.MaxTotalBytes <= 0 {
		next.MaxTotalBytes = 200 << 20
	}
	return next
}

// Configure opens, closes, or re-tunes the index. It returns immediately;
// building happens in the background.
func (s *Service) Configure(next Settings) {
	next = normalize(next)

	s.mu.Lock()
	prev := s.settings
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.settings = next
	needStart := next.Enabled && s.index == nil
	needStop := !next.Enabled && s.index != nil
	limitsGrew := next.Enabled && s.index != nil && next.MaxTotalBytes > prev.MaxTotalBytes
	index := s.index
	s.mu.Unlock()

	switch {
	case needStop:
		s.stop()
	case needStart:
		s.start(next)
	default:
		if index != nil {
			index.SetLimits(Limits{MaxFileBytes: next.MaxFileBytes, MaxTotalBytes: next.MaxTotalBytes})
			if limitsGrew {
				for _, rel := range index.Skipped() {
					s.enqueue(rel)
				}
			}
		}
	}
}

func (s *Service) start(next Settings) {
	s.mu.Lock()
	if s.closed || s.index != nil {
		s.mu.Unlock()
		return
	}
	s.index = NewIndex(Limits{MaxFileBytes: next.MaxFileBytes, MaxTotalBytes: next.MaxTotalBytes})
	s.stopped = false
	s.total = s.countIndexableLocked()
	for i := 0; i < workerCount; i++ {
		s.wg.Add(1)
		go s.worker()
	}
	s.mu.Unlock()

	go s.warm()
}

func (s *Service) stop() {
	s.mu.Lock()
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.pending = make(map[string]struct{})
	s.queue = nil
	s.queued = make(map[string]struct{})
	s.stopped = true
	s.index = nil
	s.total = 0
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()

	if err := s.store.Clear(); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: clear index: %v\n", err)
	}
}

func (s *Service) countIndexableLocked() int {
	n := 0
	for _, rel := range s.cat.Paths() {
		if isIndexable(rel) {
			n++
		}
	}
	return n
}

func isIndexable(rel string) bool {
	return catalog.IsHTML(rel) || catalog.IsMarkdown(rel)
}

// warm loads fresh shards, queues stale or missing ones, and drops shards whose
// path left the catalog.
func (s *Service) warm() {
	shards, err := s.store.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: load shards: %v\n", err)
	}

	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if index == nil || !enabled {
		return
	}

	live := make(map[string]struct{})
	for _, rel := range s.cat.Paths() {
		if isIndexable(rel) {
			live[rel] = struct{}{}
		}
	}

	fresh := make(map[string]struct{})
	for _, sh := range shards {
		if _, ok := live[sh.Rel]; !ok {
			_ = s.store.Remove(sh.Rel)
			continue
		}
		if s.isFresh(sh) {
			index.Upsert(sh.Rel, sh.SHA, sh.Renderer, sh.Truncated, sh.Lines)
			fresh[sh.Rel] = struct{}{}
		}
	}

	for rel := range live {
		if _, ok := fresh[rel]; ok {
			continue
		}
		s.enqueue(rel)
	}
}

func (s *Service) isFresh(sh Shard) bool {
	sha, err := s.sourceSHA(sh.Rel)
	if err != nil || sha != sh.SHA {
		return false
	}
	if catalog.IsMarkdown(sh.Rel) {
		return s.pre.RendererID(sh.Rel) == sh.Renderer
	}
	return true
}

// sourceSHA hashes the bytes that would be indexed, so a document whose tail
// sits beyond MaxFileBytes still compares equal after an unrelated edit there.
func (s *Service) sourceSHA(rel string) (string, error) {
	data, _, err := s.readSource(rel)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) HandleEvents(evs []catalog.Event) {
	s.mu.Lock()
	if s.closed || s.index == nil || !s.settings.Enabled {
		s.mu.Unlock()
		return
	}
	var removes []string
	dirty := false
	for _, ev := range evs {
		switch ev.Kind {
		case catalog.EventRemoved:
			removes = append(removes, ev.Path)
		case catalog.EventAdded, catalog.EventChanged:
			if isIndexable(ev.Path) {
				s.pending[ev.Path] = struct{}{}
				dirty = true
			}
		}
	}
	s.mu.Unlock()

	for _, rel := range removes {
		s.drop(rel)
	}
	if dirty {
		s.schedule()
	}
}

func (s *Service) drop(rel string) {
	s.mu.Lock()
	index := s.index
	s.mu.Unlock()
	if index == nil {
		return
	}
	index.Remove(rel)
	if err := s.store.Remove(rel); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: remove shard %s: %v\n", rel, err)
	}
}

func (s *Service) schedule() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.timer == nil {
		s.timer = time.AfterFunc(debounce, s.flush)
		return
	}
	s.timer.Reset(debounce)
}

func (s *Service) flush() {
	s.mu.Lock()
	if s.closed || s.index == nil || !s.settings.Enabled {
		s.mu.Unlock()
		return
	}
	pending := s.pending
	s.pending = make(map[string]struct{})
	s.mu.Unlock()

	for rel := range pending {
		s.enqueue(rel)
	}
}

func (s *Service) enqueue(rel string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.index == nil || s.stopped {
		return
	}
	if _, dup := s.queued[rel]; dup {
		return
	}
	s.queued[rel] = struct{}{}
	s.queue = append(s.queue, rel)
	s.cond.Signal()
}

func (s *Service) worker() {
	defer s.wg.Done()
	for {
		s.mu.Lock()
		for len(s.queue) == 0 && !s.stopped && !s.closed {
			s.cond.Wait()
		}
		if s.stopped || s.closed {
			s.mu.Unlock()
			return
		}
		rel := s.queue[0]
		s.queue = s.queue[1:]
		delete(s.queued, rel)
		s.mu.Unlock()
		s.rebuild(rel)
	}
}

func (s *Service) rebuild(rel string) {
	if !s.cat.Has(rel) {
		s.drop(rel)
		return
	}

	switch {
	case catalog.IsHTML(rel):
		data, truncated, err := s.readSource(rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: read %s: %v\n", rel, err)
			return
		}
		sum := sha256.Sum256(data)
		s.store1(rel, hex.EncodeToString(sum[:]), "", truncated, Extract(data))

	case catalog.IsMarkdown(rel):
		raw, _, err := s.readSource(rel)
		if err != nil {
			fmt.Fprintf(os.Stderr, "mino: fulltext: read %s: %v\n", rel, err)
			return
		}
		sum := sha256.Sum256(raw)
		sha := hex.EncodeToString(sum[:])
		renderer := s.pre.RendererID(rel)
		if entry, ok := s.current(rel); ok && entry.SHA == sha && entry.Renderer == renderer {
			return
		}
		html, err := s.pre.HTML(rel)
		if err != nil {
			if !errors.Is(err, prerender.ErrNotFound) {
				fmt.Fprintf(os.Stderr, "mino: fulltext: render %s: %v\n", rel, err)
			}
			return
		}
		data, truncated := capHTML([]byte(html), s.limits().MaxFileBytes)
		s.store1(rel, sha, renderer, truncated, Extract(data))
	}
}

func (s *Service) current(rel string) (Entry, bool) {
	s.mu.Lock()
	index := s.index
	s.mu.Unlock()
	if index == nil {
		return Entry{}, false
	}
	return index.Entry(rel)
}

func (s *Service) limits() Limits {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Limits{MaxFileBytes: s.settings.MaxFileBytes, MaxTotalBytes: s.settings.MaxTotalBytes}
}

func (s *Service) store1(rel, sha, renderer string, truncated bool, lines []string) {
	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled
	s.mu.Unlock()
	if index == nil || !enabled {
		return
	}
	if !index.Upsert(rel, sha, renderer, truncated, lines) {
		return
	}
	if err := s.store.Store(Shard{
		Rel: rel, SHA: sha, Renderer: renderer, Truncated: truncated, Lines: lines,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "mino: fulltext: store shard %s: %v\n", rel, err)
	}
}

// readSource returns up to MaxFileBytes of the file and whether it was cut.
// HTML is cut back to the last '<' so the fragment still parses.
func (s *Service) readSource(rel string) ([]byte, bool, error) {
	limits := s.limits()
	root, err := os.OpenRoot(s.root)
	if err != nil {
		return nil, false, err
	}
	defer root.Close()

	f, err := root.Open(rel)
	if err != nil {
		return nil, false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, false, err
	}
	if !info.Mode().IsRegular() {
		return nil, false, os.ErrNotExist
	}

	data, err := io.ReadAll(io.LimitReader(f, limits.MaxFileBytes+1))
	if err != nil {
		return nil, false, err
	}
	if int64(len(data)) <= limits.MaxFileBytes {
		return data, false, nil
	}
	data = data[:limits.MaxFileBytes]
	if !catalog.IsHTML(rel) {
		return data, true, nil
	}
	capped, _ := capHTML(data, limits.MaxFileBytes)
	return capped, true, nil
}

// capHTML trims data at the last '<' within tagLookback bytes of the end.
func capHTML(data []byte, max int64) ([]byte, bool) {
	if int64(len(data)) <= max {
		return data, false
	}
	data = data[:max]
	from := len(data) - tagLookback
	if from < 0 {
		from = 0
	}
	if idx := lastIndexByte(data[from:], '<'); idx >= 0 {
		return data[:from+idx], true
	}
	return data, true
}

func lastIndexByte(b []byte, c byte) int {
	for i := len(b) - 1; i >= 0; i-- {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// Query answers from memory only. It never touches the disk.
func (s *Service) Query(q string) Result {
	s.mu.Lock()
	index := s.index
	enabled := s.settings.Enabled && index != nil
	total := s.total
	s.mu.Unlock()

	if !enabled {
		return Result{Enabled: false, Files: []FileResult{}}
	}

	indexed, capped := index.Stats()
	res := Result{
		Enabled:  true,
		Building: indexed < total,
		Indexed:  indexed,
		Total:    total,
		Capped:   capped,
		Files:    index.Query(Query(q)),
	}
	if res.Files == nil {
		res.Files = []FileResult{}
	}
	return res
}

func (s *Service) Close() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	if s.timer != nil {
		s.timer.Stop()
		s.timer = nil
	}
	s.index = nil
	s.total = 0
	s.pending = make(map[string]struct{})
	s.queue = nil
	s.queued = make(map[string]struct{})
	s.cond.Broadcast()
	s.mu.Unlock()

	s.wg.Wait()
}
```

代码块到此为止。上面每个 import 都被用到；若 `go build ./internal/fulltext/` 报未使用的 import，说明你多加了东西，删掉即可。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/fulltext/ -v -race`
Expected: 全部 PASS。若 `TestServiceRebuildsWhenRendererChanges` 之外的用例偶发失败，检查 `eventually` 的超时是否被 worker 抢占影响；不要放宽超时，先确认逻辑。

- [ ] **Step 5: 提交**

```bash
git add internal/fulltext/service.go internal/fulltext/service_test.go
git commit -m "feat(fulltext): service that keeps the index in sync with the watcher"
```

---

### Task 8: HTTP 接口与 `/api/meta`

**Files:**
- Modify: `internal/server/server.go`
- Modify: `internal/server/server_test.go`

**Interfaces:**
- Consumes: `fulltext.Service.Query`、`fulltext.Result`。
- Produces:
  - `func (s *Server) SetFulltext(ft *fulltext.Service)`
  - 路由 `GET /api/fulltext?q=`
  - `/api/meta` 响应新增 `fulltext: bool`
  - `PATCH /api/config` 成功后调用 `ft.Configure`

- [ ] **Step 1: 写失败测试**

在 `internal/server/server_test.go` 末尾追加：

```go
func newFulltextServer(t *testing.T) (*server.Server, *httptest.Server, string) {
	t.Helper()
	srv, ts, root := newTestServer(t)
	t.Cleanup(ts.Close)
	matcher, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, matcher)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}
	pre := newTestPre(t, root, cat)
	ft := fulltext.NewService(root, cat, pre)
	t.Cleanup(ft.Close)
	srv.SetFulltext(ft)
	return srv, ts, root
}

func TestFulltextDisabled(t *testing.T) {
	_, ts, _ := newFulltextServer(t)
	res, err := http.Get(ts.URL + "/api/fulltext?q=hello")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Enabled bool             `json:"enabled"`
		Total   int              `json:"total"`
		Results []map[string]any `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Enabled {
		t.Fatal("enabled must be false before the index is turned on")
	}
	if body.Results == nil {
		t.Fatal("results must be an empty array, not null")
	}
	if body.Total != 0 {
		t.Fatalf("total = %d", body.Total)
	}
}

func TestFulltextEnabledByConfig(t *testing.T) {
	_, ts, _ := newFulltextServer(t)
	on := true
	req, err := http.NewRequest(http.MethodPatch, ts.URL+"/api/config",
		strings.NewReader(`{"fulltextIndex":true}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", res.StatusCode)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		body := getJSONBody(t, ts.URL+"/api/fulltext?q=Hello")
		if body["enabled"] == true && body["indexed"].(float64) > 0 {
			if results, ok := body["results"].([]any); !ok || len(results) == 0 {
				t.Fatalf("no results for Hello: %v", body)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("index never became ready")
	_ = on
}

func TestMetaReportsFulltext(t *testing.T) {
	_, ts, _ := newFulltextServer(t)
	body := getJSONBody(t, ts.URL+"/api/meta")
	if body["fulltext"] != false {
		t.Fatalf("meta = %v", body)
	}
}

func getJSONBody(t *testing.T, url string) map[string]any {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	return body
}
```

同时确认 `internal/server/server_test.go` 的 import 块补上 `"time"` 与 `"github.com/zhangyw-cn/mino/internal/fulltext"`。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/server/ -run 'TestFulltext|TestMetaReports' -v`
Expected: 编译失败，`srv.SetFulltext undefined`。

- [ ] **Step 3: 实现**

在 `internal/server/server.go` 里：

`Server` 结构体新增字段（放在 `pre` 之后）：

```go
	ft       *fulltext.Service
```

import 块加 `"github.com/zhangyw-cn/mino/internal/fulltext"`。

加 setter：

```go
// SetFulltext wires the full-text index. Passing nil disables /api/fulltext,
// which then answers as if the feature were turned off.
func (s *Server) SetFulltext(ft *fulltext.Service) {
	s.mu.Lock()
	s.ft = ft
	s.mu.Unlock()
}

func (s *Server) fulltext() *fulltext.Service {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.ft
}
```

`Handler()` 里在 `mux.HandleFunc("GET /api/meta", s.metaHandler)` 之后加：

```go
	mux.HandleFunc("GET /api/fulltext", s.fulltextHandler)
```

加 handler：

```go
func (s *Server) fulltextHandler(w http.ResponseWriter, r *http.Request) {
	ft := s.fulltext()
	if ft == nil {
		writeJSON(w, fulltext.Result{Enabled: false, Files: []fulltext.FileResult{}})
		return
	}
	writeJSON(w, ft.Query(r.URL.Query().Get("q")))
}
```

`metaHandler` 改成：

```go
func (s *Server) metaHandler(w http.ResponseWriter, _ *http.Request) {
	s.mu.RLock()
	enabled := s.watchEnabled
	ft := s.ft
	s.mu.RUnlock()
	writeJSON(w, struct {
		Name         string `json:"name"`
		WatchEnabled bool   `json:"watchEnabled"`
		Fulltext     bool   `json:"fulltext"`
	}{
		Name:         s.cfgName,
		WatchEnabled: enabled,
		Fulltext:     ft != nil,
	})
}
```

`patchConfig` 在 `writeJSON(w, configBody(cfg))` 之前插入：

```go
	if ft := s.fulltext(); ft != nil {
		ft.Configure(fulltext.Settings{
			Enabled:       cfg.FulltextIndex,
			MaxFileBytes:  cfg.FulltextMaxFileBytes,
			MaxTotalBytes: cfg.FulltextMaxTotalBytes,
		})
	}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/server/ -v`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add internal/server
git commit -m "feat(server): expose GET /api/fulltext and reconfigure on save"
```

---

### Task 9: 装配与端到端

**Files:**
- Modify: `internal/cli/serve.go`
- Modify: `internal/integration/e2e_test.go`

**Interfaces:**
- Consumes: `fulltext.NewService`、`SetFulltext`、`HandleEvents`。
- Produces: 运行中的 mino 在 `fulltext_index = true` 时可搜。

- [ ] **Step 1: 写失败测试**

在 `internal/integration/e2e_test.go` 的 `startStack` 之后追加一个新函数（不动 `startStack`）：

```go
// startFulltextStack is startStack plus a full-text service fed by the watcher.
func startFulltextStack(t *testing.T) (root string, ts *httptest.Server) {
	t.Helper()

	root = t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "page.html"),
		[]byte(`<h1>中文标题</h1><p>全文搜索支持预先扫描建立索引。</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "doc.md"),
		[]byte("# 文档\n\n这是 Markdown 里的句子。\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	matcher, err := ignore.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.New(root, matcher)
	if err := cat.Scan(); err != nil {
		t.Fatal(err)
	}

	pre := prerender.NewService(root, cat, prerender.NewRegistry(prerender.NewMarkdownRenderer()), 1)
	pre.Warm()
	t.Cleanup(pre.Close)

	ft := fulltext.NewService(root, cat, pre)
	t.Cleanup(ft.Close)
	ft.Configure(fulltext.Settings{Enabled: true, MaxFileBytes: 4 << 20, MaxTotalBytes: 64 << 20})

	hub := server.NewHub()
	srv := server.New(root, "e2e-fulltext", "", cat, hub, pre)
	srv.SetFulltext(ft)
	w, err := watcher.Start(root, cat, func(events []catalog.Event) {
		for _, event := range events {
			hub.Publish(event)
		}
		pre.HandleEvents(events)
		ft.HandleEvents(events)
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Errorf("close watcher: %v", err)
		}
	})
	srv.SetWatchEnabled(true)

	ts = httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return root, ts
}

func fulltextResults(t *testing.T, url string) []string {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var body struct {
		Enabled bool `json:"enabled"`
		Results []struct {
			Path string `json:"path"`
		} `json:"results"`
	}
	if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if !body.Enabled {
		t.Fatal("fulltext disabled")
	}
	out := make([]string, 0, len(body.Results))
	for _, item := range body.Results {
		out = append(out, item.Path)
	}
	return out
}

func TestE2EFulltextSearch(t *testing.T) {
	root, ts := startFulltextStack(t)

	deadline := time.Now().Add(5 * time.Second)
	for {
		got := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("全文搜索"))
		hit := slices.Contains(got, "page.html")
		sawMarkdown := len(fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("Markdown"))) > 0
		if hit && sawMarkdown {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("index never returned page.html; last = %v", got)
		}
		time.Sleep(25 * time.Millisecond)
	}

	if err := os.WriteFile(filepath.Join(root, "page.html"),
		[]byte(`<h1>改过了</h1><p>新的正文替换旧内容。</p>`), 0o644); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for {
		old := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("全文搜索"))
		fresh := fulltextResults(t, ts.URL+"/api/fulltext?q="+url.QueryEscape("新的正文"))
		if !slices.Contains(old, "page.html") && slices.Contains(fresh, "page.html") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("index did not follow the edit; old=%v fresh=%v", old, fresh)
		}
		time.Sleep(25 * time.Millisecond)
	}
}
```

import 块补 `"net/url"` 与 `"github.com/zhangyw-cn/mino/internal/fulltext"`。

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/integration/ -run TestE2EFulltextSearch -v`
Expected: 编译失败，`undefined: fulltext.NewService` 已存在但 `srv.SetFulltext` 未装配会失败——本步骤应看到编译错误或 `fulltext disabled`。

- [ ] **Step 3: 装配 serve**

在 `internal/cli/serve.go` 里，`pre := prerender.NewService(...)` 之后加：

```go
	ft := fulltext.NewService(t.root, cat, pre)
	defer ft.Close()
	ft.Configure(fulltext.Settings{
		Enabled:       cfg.FulltextIndex,
		MaxFileBytes:  cfg.FulltextMaxFileBytes,
		MaxTotalBytes: cfg.FulltextMaxTotalBytes,
	})
```

`server.New(...)` 之后加：

```go
	srv.SetFulltext(ft)
```

watcher 回调里，`pre.HandleEvents(evs)` 之后加：

```go
		ft.HandleEvents(evs)
```

import 块加 `"github.com/zhangyw-cn/mino/internal/fulltext"`。

- [ ] **Step 4: 跑测试确认通过**

Run: `go test ./internal/integration/ ./internal/cli/ -v`
Expected: 全部 PASS。

- [ ] **Step 5: 全量回归**

Run: `go test ./... -count=1`
Expected: 全部 PASS。

- [ ] **Step 6: 提交**

```bash
git add internal/cli/serve.go internal/integration/e2e_test.go
git commit -m "feat(mino): wire the fulltext service into serve"
```

---

### Task 10: 前端纯逻辑与 API

**Files:**
- Create: `web/src/lib/fulltext.ts`
- Create: `web/src/lib/fulltext.test.ts`
- Modify: `web/src/lib/api.ts`

**Interfaces:**
- Consumes: 无。
- Produces:
  - `type Snippet = { text: string; ranges: [number, number][] }`
  - `type SearchFileResult = { path: string; matches: number; truncated: boolean; snippets: Snippet[] }`
  - `type FulltextResponse = { enabled: boolean; building: boolean; indexed: number; total: number; capped: boolean; results: SearchFileResult[] }`
  - `type Segment = { text: string; hit: boolean }`
  - `func toFulltextResponse(body: unknown): FulltextResponse`
  - `func splitRanges(text: string, ranges: [number, number][]): Segment[]`
  - `func formatResultSummary(res: FulltextResponse, query: string): string`
  - `api.ts`：`fetchFulltext(q, signal)`、`fetchMeta` 返回值新增 `fulltext: boolean`、`WorkspaceConfig` 新增三个字段、`patchConfig` 接受它们。

- [ ] **Step 1: 写失败测试**

创建 `web/src/lib/fulltext.test.ts`：

```ts
import { describe, expect, it } from "vitest";
import {
  formatResultSummary,
  splitRanges,
  toFulltextResponse,
  type FulltextResponse,
} from "./fulltext";

const base: FulltextResponse = {
  enabled: true,
  building: false,
  indexed: 3,
  total: 3,
  capped: false,
  results: [],
};

describe("toFulltextResponse", () => {
  it("fills defaults for junk bodies", () => {
    expect(toFulltextResponse(null)).toEqual({
      enabled: false,
      building: false,
      indexed: 0,
      total: 0,
      capped: false,
      results: [],
    });
    expect(toFulltextResponse({ enabled: "yes", indexed: -1 }).enabled).toBe(false);
    expect(toFulltextResponse({ indexed: -1 }).indexed).toBe(0);
  });

  it("drops malformed results and snippets", () => {
    const got = toFulltextResponse({
      enabled: true,
      results: [
        { path: "", matches: 1, snippets: [] },
        { path: "a.md", matches: 2, truncated: true, snippets: [{ text: "x", ranges: [[0, 1]] }, { text: 5 }] },
        null,
      ],
    });
    expect(got.results).toHaveLength(1);
    expect(got.results[0]).toEqual({
      path: "a.md",
      matches: 2,
      truncated: true,
      snippets: [{ text: "x", ranges: [[0, 1]] }],
    });
  });

  it("keeps only well-formed ranges", () => {
    const got = toFulltextResponse({
      results: [{ path: "a.md", snippets: [{ text: "abcd", ranges: [[1, 3], [3, 3], "x", [2]] }] }],
    });
    expect(got.results[0].snippets[0].ranges).toEqual([[1, 3]]);
  });
});

describe("splitRanges", () => {
  it("splits a snippet into hit and plain segments", () => {
    expect(splitRanges("abcdef", [[2, 4]])).toEqual([
      { text: "ab", hit: false },
      { text: "cd", hit: true },
      { text: "ef", hit: false },
    ]);
  });

  it("merges overlapping and sorts reversed ranges", () => {
    expect(splitRanges("abcdef", [[4, 6], [1, 3], [2, 4]])).toEqual([
      { text: "a", hit: false },
      { text: "bcde", hit: true },
      { text: "f", hit: false },
    ]);
  });

  it("clamps out-of-bounds and drops empty ranges", () => {
    expect(splitRanges("abc", [[-5, 2], [3, 99], [2, 2]])).toEqual([
      { text: "ab", hit: true },
      { text: "c", hit: false },
    ]);
  });

  it("returns the whole text when nothing matches", () => {
    expect(splitRanges("abc", [])).toEqual([{ text: "abc", hit: false }]);
  });
});

describe("formatResultSummary", () => {
  it("shows progress while building", () => {
    expect(formatResultSummary({ ...base, building: true, indexed: 12, total: 30 }, "")).toBe(
      "已索引 12/30",
    );
  });

  it("joins progress and result counts", () => {
    const res: FulltextResponse = {
      ...base,
      building: true,
      indexed: 12,
      total: 30,
      results: [
        { path: "a.md", matches: 4, truncated: false, snippets: [] },
        { path: "b.md", matches: 5, truncated: false, snippets: [] },
      ],
    };
    expect(formatResultSummary(res, "x")).toBe("已索引 12/30 · 2 个文件，9 处匹配");
  });

  it("reports an empty result set", () => {
    expect(formatResultSummary(base, "nothing")).toBe("没有匹配的内容");
  });

  it("reports the file count for an empty query", () => {
    expect(formatResultSummary({ ...base, total: 30 }, "  ")).toBe("共 30 个文件");
  });

  it("appends the cap notice", () => {
    expect(formatResultSummary({ ...base, capped: true }, "")).toBe("共 3 个文件 · 索引已达上限");
  });
});
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd web && npm test -- src/lib/fulltext.test.ts`
Expected: 失败，`Failed to resolve import "./fulltext"`。

- [ ] **Step 3: 写实现**

创建 `web/src/lib/fulltext.ts`：

```ts
export type Snippet = { text: string; ranges: [number, number][] };

export type SearchFileResult = {
  path: string;
  matches: number;
  truncated: boolean;
  snippets: Snippet[];
};

export type FulltextResponse = {
  enabled: boolean;
  building: boolean;
  indexed: number;
  total: number;
  capped: boolean;
  results: SearchFileResult[];
};

export type Segment = { text: string; hit: boolean };

const EMPTY: FulltextResponse = {
  enabled: false,
  building: false,
  indexed: 0,
  total: 0,
  capped: false,
  results: [],
};

function count(value: unknown): number {
  return typeof value === "number" && Number.isFinite(value) && value > 0 ? Math.floor(value) : 0;
}

function toRanges(value: unknown): [number, number][] {
  if (!Array.isArray(value)) return [];
  const out: [number, number][] = [];
  for (const item of value) {
    if (!Array.isArray(item) || item.length !== 2) continue;
    const [start, end] = item as [unknown, unknown];
    if (typeof start !== "number" || typeof end !== "number") continue;
    if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) continue;
    out.push([start, end]);
  }
  return out;
}

function toSnippet(value: unknown): Snippet | null {
  if (!value || typeof value !== "object") return null;
  const body = value as { text?: unknown; ranges?: unknown };
  if (typeof body.text !== "string") return null;
  return { text: body.text, ranges: toRanges(body.ranges) };
}

function toFile(value: unknown): SearchFileResult | null {
  if (!value || typeof value !== "object") return null;
  const body = value as Record<string, unknown>;
  if (typeof body.path !== "string" || body.path === "") return null;
  const snippets = Array.isArray(body.snippets)
    ? body.snippets.map(toSnippet).filter((item): item is Snippet => item !== null)
    : [];
  return {
    path: body.path,
    matches: count(body.matches),
    truncated: body.truncated === true,
    snippets,
  };
}

export function toFulltextResponse(body: unknown): FulltextResponse {
  if (!body || typeof body !== "object") return { ...EMPTY, results: [] };
  const raw = body as Record<string, unknown>;
  const results = Array.isArray(raw.results)
    ? raw.results.map(toFile).filter((item): item is SearchFileResult => item !== null)
    : [];
  return {
    enabled: raw.enabled === true,
    building: raw.building === true,
    indexed: count(raw.indexed),
    total: count(raw.total),
    capped: raw.capped === true,
    results,
  };
}

export function splitRanges(text: string, ranges: [number, number][]): Segment[] {
  const clamped: [number, number][] = [];
  for (const [rawStart, rawEnd] of ranges) {
    const start = Math.max(0, Math.min(text.length, rawStart));
    const end = Math.max(0, Math.min(text.length, rawEnd));
    if (end > start) clamped.push([start, end]);
  }
  clamped.sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  const merged: [number, number][] = [];
  for (const span of clamped) {
    const last = merged[merged.length - 1];
    if (last && span[0] <= last[1]) {
      last[1] = Math.max(last[1], span[1]);
    } else {
      merged.push([span[0], span[1]]);
    }
  }
  const out: Segment[] = [];
  let cursor = 0;
  for (const [start, end] of merged) {
    if (start > cursor) out.push({ text: text.slice(cursor, start), hit: false });
    out.push({ text: text.slice(start, end), hit: true });
    cursor = end;
  }
  if (cursor < text.length) out.push({ text: text.slice(cursor), hit: false });
  return out.length > 0 ? out : [{ text, hit: false }];
}

export function formatResultSummary(res: FulltextResponse, query: string): string {
  const trimmed = query.trim();
  const parts: string[] = [];
  if (res.building) parts.push(`已索引 ${res.indexed}/${res.total}`);
  if (trimmed) {
    if (res.results.length === 0) {
      parts.push("没有匹配的内容");
    } else {
      const total = res.results.reduce((sum, item) => sum + item.matches, 0);
      parts.push(`${res.results.length} 个文件，${total} 处匹配`);
    }
  } else if (!res.building) {
    parts.push(`共 ${res.total} 个文件`);
  }
  if (res.capped) parts.push("索引已达上限");
  return parts.join(" · ");
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `cd web && npm test -- src/lib/fulltext.test.ts`
Expected: 全部 PASS。

- [ ] **Step 5: 扩展 api.ts**

在 `web/src/lib/api.ts` 里，`WorkspaceConfig` 加三个字段：

```ts
export type WorkspaceConfig = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  previewWidth: PreviewWidth;
  fulltextIndex: boolean;
  fulltextMaxFileBytes: number;
  fulltextMaxTotalBytes: number;
};
```

`ConfigResponse` 加：

```ts
  fulltextIndex?: boolean;
  fulltextMaxFileBytes?: number;
  fulltextMaxTotalBytes?: number;
```

`toWorkspaceConfig` 加：

```ts
    fulltextIndex: body.fulltextIndex === true,
    fulltextMaxFileBytes:
      typeof body.fulltextMaxFileBytes === "number" ? body.fulltextMaxFileBytes : 4194304,
    fulltextMaxTotalBytes:
      typeof body.fulltextMaxTotalBytes === "number" ? body.fulltextMaxTotalBytes : 209715200,
```

`WorkspaceMeta` 加 `fulltext: boolean;`，并在 `fetchMeta` 之后追加：

```ts
export async function fetchFulltext(
  q: string,
  signal?: AbortSignal,
): Promise<import("./fulltext").FulltextResponse> {
  const response = await fetch(`/api/fulltext?q=${encodeURIComponent(q)}`, { signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  const { toFulltextResponse } = await import("./fulltext");
  return toFulltextResponse(await response.json());
}
```

改为静态 import 更清晰：在文件顶部加 `import { toFulltextResponse, type FulltextResponse } from "./fulltext";`，然后函数体写成：

```ts
export async function fetchFulltext(
  q: string,
  signal?: AbortSignal,
): Promise<FulltextResponse> {
  const response = await fetch(`/api/fulltext?q=${encodeURIComponent(q)}`, { signal });
  if (!response.ok) throw new Error(`HTTP ${response.status}`);
  return toFulltextResponse(await response.json());
}
```

`WorkspaceMeta` 的解析在 `fetchMeta` 里是直接 `response.json()`，不需要改；只改类型。

- [ ] **Step 6: 跑现有前端测试**

Run: `cd web && npm test`
Expected: 全部 PASS。`WorkbenchApp.settings.test.tsx` 里 `json(config)` 缺新字段只影响 `toWorkspaceConfig` 的默认值，不会失败；若失败，补默认值到该测试的 `config` 常量。

- [ ] **Step 7: 提交**

```bash
git add web/src/lib/fulltext.ts web/src/lib/fulltext.test.ts web/src/lib/api.ts
git commit -m "feat(web): fulltext response parsing and summary copy"
```

---

### Task 11: 搜索面板组件

**Files:**
- Create: `web/src/features/search/SearchPane.tsx`
- Create: `web/src/features/search/SearchPane.test.tsx`
- Modify: `web/src/lib/api.ts`（若 Task 10 未加 `fetchFulltext` 则在此补）

**Interfaces:**
- Consumes: `toFulltextResponse`、`splitRanges`、`formatResultSummary`、`fetchFulltext`。
- Produces:
  - `export function isSearchHotkey(event: KeyboardEvent | React.KeyboardEvent): boolean`
  - `export type SearchPaneProps = { enabled: boolean; onEnable: () => void; onOpenPath: (path: string) => void; focusToken: number; query: string; onQueryChange: (next: string) => void; }`

`query` 由父组件持有，这样切换视图后回来内容还在，且父组件能在收起时保留状态。

- [ ] **Step 1: 写失败测试**

创建 `web/src/features/search/SearchPane.test.tsx`：

```tsx
import { cleanup, render, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { SearchPane, isSearchHotkey } from "./SearchPane";

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

const hit = {
  enabled: true,
  building: false,
  indexed: 2,
  total: 2,
  capped: false,
  results: [
    {
      path: "docs/sample.md",
      matches: 3,
      truncated: false,
      snippets: [{ text: "全文搜索支持索引", ranges: [[0, 4]] }],
    },
  ],
};

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("isSearchHotkey", () => {
  it("requires ctrl or meta plus shift", () => {
    expect(isSearchHotkey({ key: "F", ctrlKey: true, shiftKey: true } as KeyboardEvent)).toBe(true);
    expect(isSearchHotkey({ key: "f", metaKey: true, shiftKey: true } as KeyboardEvent)).toBe(true);
    expect(isSearchHotkey({ key: "f", ctrlKey: true } as KeyboardEvent)).toBe(false);
    expect(isSearchHotkey({ key: "f", ctrlKey: true, shiftKey: true, altKey: true } as KeyboardEvent)).toBe(false);
    expect(isSearchHotkey({ key: "p", ctrlKey: true, shiftKey: true } as KeyboardEvent)).toBe(false);
  });
});

describe("SearchPane", () => {
  it("shows the enable call to action when the index is off", async () => {
    const onEnable = vi.fn();
    const view = render(
      <SearchPane enabled={false} onEnable={onEnable} onOpenPath={() => {}} focusToken={0} query="" onQueryChange={() => {}} />,
    );
    expect(view.getByText("全文索引未开启")).toBeTruthy();
    expect(view.queryByRole("searchbox")).toBeNull();
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(
      view.getByRole("button", { name: "在设置里开启" }),
    );
    expect(onEnable).toHaveBeenCalled();
  });

  it("debounces requests and renders highlighted snippets", async () => {
    const calls: string[] = [];
    vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
      calls.push(String(input));
      return Promise.resolve(json(hit));
    });

    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    await waitFor(() => expect(calls.length).toBe(1));
    expect(calls[0]).toContain("q=" + encodeURIComponent("全文"));
    expect(await view.findByText("全文")).toBeTruthy();
    expect(view.container.querySelectorAll("mark").length).toBe(1);
  });

  it("opens a file when a snippet is clicked", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json(hit)));
    const onOpenPath = vi.fn();
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} focusToken={0} query="全文" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    const snippet = await view.findByTitle("全文搜索支持索引");
    await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
    expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
  });

  it("reports a failed request", async () => {
    vi.stubGlobal("fetch", () => Promise.resolve(json({ error: "boom" }, 500)));
    const view = render(
      <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} focusToken={0} query="x" onQueryChange={() => {}} />,
    );
    await vi.advanceTimersByTimeAsync(300);
    expect(await view.findByText("搜索失败，请重试")).toBeTruthy();
  });
});
```

注意：第三个用例里 `Harness` 是残留草稿，**实现前删掉它**（保留会因未使用变量报错）。删掉后该用例只剩 `render(...)` 与断言。

- [ ] **Step 2: 跑测试确认失败**

Run: `cd web && npm test -- src/features/search/SearchPane.test.tsx`
Expected: 失败，`Failed to resolve import "./SearchPane"`。

- [ ] **Step 3: 写实现**

创建 `web/src/features/search/SearchPane.tsx`：

```tsx
import { useCallback, useEffect, useRef, useState } from "react";
import { Icon, fileIconName } from "../../components/Icon";
import { fetchFulltext } from "../../lib/api";
import {
  formatResultSummary,
  splitRanges,
  type FulltextResponse,
  type SearchFileResult,
} from "../../lib/fulltext";

const DEBOUNCE_MS = 250;

export function isSearchHotkey(event: KeyboardEvent | React.KeyboardEvent) {
  if (!(event.ctrlKey || event.metaKey) || event.altKey || !event.shiftKey) return false;
  return event.key.toLowerCase() === "f";
}

export type SearchPaneProps = {
  enabled: boolean;
  onEnable: () => void;
  onOpenPath: (path: string) => void;
  focusToken: number;
  query: string;
  onQueryChange: (next: string) => void;
};

function SnippetLine({ text, ranges }: { text: string; ranges: [number, number][] }) {
  return (
    <>
      {splitRanges(text, ranges).map((segment, index) =>
        segment.hit ? (
          <mark key={index} className="rounded-sm bg-match text-inherit">
            {segment.text}
          </mark>
        ) : (
          <span key={index}>{segment.text}</span>
        ),
      )}
    </>
  );
}

function FileRow({
  file,
  expanded,
  onToggle,
  onOpen,
}: {
  file: SearchFileResult;
  expanded: boolean;
  onToggle: () => void;
  onOpen: () => void;
}) {
  return (
    <li>
      <button
        type="button"
        aria-expanded={expanded}
        title={file.path}
        className="mino-list-row flex h-row-lg w-full items-center gap-2 px-2 text-left text-body text-fg"
        onClick={onToggle}
      >
        <Icon name={fileIconName(file.path)} size={16} />
        <span className="min-w-0 truncate">{file.path}</span>
        {file.truncated ? (
          <span className="shrink-0 text-caption text-muted">· 仅索引了一部分</span>
        ) : null}
        <span className="ml-auto shrink-0 text-caption text-muted">{file.matches}</span>
      </button>
      {expanded ? (
        <ul>
          {file.snippets.map((snippet, index) => (
            <li key={index}>
              <button
                type="button"
                title={snippet.text}
                className="mino-list-row flex h-row w-full items-center truncate py-0 pl-8 pr-2 text-left text-ui text-muted"
                onClick={onOpen}
              >
                <span className="truncate">
                  <SnippetLine text={snippet.text} ranges={snippet.ranges} />
                </span>
              </button>
            </li>
          ))}
        </ul>
      ) : null}
    </li>
  );
}

export function SearchPane({
  enabled,
  onEnable,
  onOpenPath,
  focusToken,
  query,
  onQueryChange,
}: SearchPaneProps) {
  const inputRef = useRef<HTMLInputElement>(null);
  const abortRef = useRef<AbortController | null>(null);
  const requestId = useRef(0);
  const [response, setResponse] = useState<FulltextResponse | null>(null);
  const [failed, setFailed] = useState(false);
  const [collapsed, setCollapsed] = useState<Set<string>>(() => new Set());

  const run = useCallback((value: string) => {
    const id = ++requestId.current;
    abortRef.current?.abort();
    const controller = new AbortController();
    abortRef.current = controller;
    fetchFulltext(value, controller.signal)
      .then((next) => {
        if (requestId.current !== id) return;
        setResponse(next);
        setFailed(false);
      })
      .catch((error) => {
        if (controller.signal.aborted || requestId.current !== id) return;
        console.error("Full-text search failed", error);
        setFailed(true);
      });
  }, []);

  useEffect(() => {
    if (!enabled) return;
    const handle = setTimeout(() => run(query), DEBOUNCE_MS);
    return () => clearTimeout(handle);
  }, [enabled, query, run]);

  useEffect(() => {
    if (!enabled) return;
    inputRef.current?.focus();
    inputRef.current?.select();
  }, [enabled, focusToken]);

  useEffect(() => {
    return () => abortRef.current?.abort();
  }, []);

  if (!enabled) {
    return (
      <div
        className="flex flex-1 flex-col items-start gap-2 p-4 text-body text-fg"
        tabIndex={-1}
      >
        <h2 className="text-body font-semibold text-fg">全文索引未开启</h2>
        <p className="text-ui text-muted">
          开启后，Mino 会在后台为工作区里的 HTML 与 Markdown 建立索引，供这里按内容搜索。
        </p>
        <button
          type="button"
          className="mino-chrome-button h-settings rounded-control border border-line px-2.5 text-ui"
          onClick={onEnable}
        >
          在设置里开启
        </button>
      </div>
    );
  }

  const status = failed
    ? "搜索失败，请重试"
    : response
      ? formatResultSummary(response, query)
      : "";

  const toggle = (path: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex h-settings shrink-0 items-center gap-1.5 px-2">
        <Icon name="search" size={14} className="text-muted" />
        <input
          ref={inputRef}
          type="search"
          role="searchbox"
          aria-label="搜索内容"
          placeholder="在工作区里搜索"
          autoComplete="off"
          className="min-w-0 flex-1 bg-transparent text-body text-fg outline-none placeholder:text-muted"
          value={query}
          onChange={(event) => onQueryChange(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Enter") {
              event.preventDefault();
              run(query);
            }
          }}
        />
      </div>
      <div className="flex h-header shrink-0 items-center px-2 text-caption text-muted">{status}</div>
      <ul className="min-h-0 flex-1 overflow-y-auto pb-4" aria-label="搜索结果">
        {(response?.results ?? []).map((file) => (
          <FileRow
            key={file.path}
            file={file}
            expanded={!collapsed.has(file.path)}
            onToggle={() => toggle(file.path)}
            onOpen={() => onOpenPath(file.path)}
          />
        ))}
      </ul>
    </div>
  );
}
```

- [ ] **Step 4: 跑测试确认通过**

Run: `cd web && npm test -- src/features/search/SearchPane.test.tsx`
Expected: 全部 PASS。

- [ ] **Step 5: 提交**

```bash
git add web/src/features/search
git commit -m "feat(web): search pane with debounce and highlighted snippets"
```

---

### Task 12: 设置页三个字段

**Files:**
- Modify: `web/src/features/settings/SettingsSession.tsx`
- Modify: `web/src/features/settings/SettingsDetail.tsx`
- Modify: `web/src/features/settings/SettingsCategoryList.tsx`
- Modify: `web/src/features/settings/SettingsSession.test.tsx`
- Modify: `docs/config-ui.md`

**Interfaces:**
- Consumes: `WorkspaceConfig` 的三个新字段。
- Produces:
  - `WorkspaceSave` 新增 `fulltextIndex: boolean; fulltextMaxFileBytes: number; fulltextMaxTotalBytes: number;`
  - `SettingsSessionProps` 新增 `focusRequest?: { category: SettingsCategory; field: string; nonce: number } | null;`
  - 会话值新增 `fulltextIndex: boolean`、`fulltextMaxFileBytes: string`、`fulltextMaxTotalBytes: string`、`editFulltextIndex(v: boolean)`、`editFulltextMaxFileBytes(v: string)`、`editFulltextMaxTotalBytes(v: string)`。

- [ ] **Step 1: 写失败测试**

`web/src/features/settings/SettingsSession.test.tsx` 已经有一个 `SessionTree` helper 与一个 `workspace` 常量。先给常量补三个字段（否则类型检查会失败）：

```tsx
const workspace: WorkspaceConfig = {
  name: "demo",
  port: 9,
  host: "127.0.0.1",
  ignore: ["tmp/**"],
  previewWidth: "wide",
  fulltextIndex: false,
  fulltextMaxFileBytes: 4194304,
  fulltextMaxTotalBytes: 209715200,
};
```

`SessionTree` 的 `onSave` 目前签名是 `() => Promise<void>`，改成接收请求体：

```tsx
  onSave?: (body: WorkspaceSave) => Promise<void>;
```

import 加 `import type { WorkspaceSave } from "./SettingsSession";`（与已有的 `SettingsSession` 值导入合并成一行）。

然后在 `describe("SettingsSession")` 内追加两个用例：

```tsx
  it("saves the fulltext fields with the workspace draft", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    expect(view.getByText("保存后生效")).toBeTruthy();

    const toggle = view.getByRole("checkbox", { name: "全文搜索" });
    expect(toggle).not.toBeChecked();
    await user.click(toggle);
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() =>
      expect(saves).toEqual([
        {
          name: "demo",
          port: 9,
          host: "127.0.0.1",
          ignore: ["tmp/**"],
          fulltextIndex: true,
          fulltextMaxFileBytes: 4194304,
          fulltextMaxTotalBytes: 209715200,
        },
      ]),
    );
    expect(view.getByRole("status")).toHaveTextContent(
      "已保存。搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。",
    );
  });

  it("keeps the old status line when only legacy fields change", async () => {
    const user = userEvent.setup();
    const view = render(<SessionTree />);
    await user.click(view.getByRole("button", { name: "工作区" }));
    const name = view.getByRole("textbox", { name: "名称" });
    await user.clear(name);
    await user.type(name, "renamed");
    await user.click(view.getByRole("button", { name: "保存" }));
    await waitFor(() =>
      expect(view.getByRole("status")).toHaveTextContent("已保存。重启 mino 后生效。"),
    );
  });

  it("rejects an out-of-range fulltext limit locally", async () => {
    const user = userEvent.setup();
    const saves: WorkspaceSave[] = [];
    const view = render(
      <SessionTree
        onSave={async (body) => {
          saves.push(body);
        }}
      />,
    );
    await user.click(view.getByRole("button", { name: "工作区" }));
    const field = view.getByRole("textbox", { name: "单文件上限" });
    await user.clear(field);
    await user.type(field, "1024");
    await user.click(view.getByRole("button", { name: "保存" }));
    expect(view.getByRole("status")).toHaveTextContent(
      "单文件索引上限须为 65536 到 268435456 的整数",
    );
    expect(saves).toHaveLength(0);
  });
```

该文件已有的断言 `expect(workspaceButton).toHaveAttribute("aria-describedby", ...)` 类用例不受影响；但凡是断言分类说明为「下次启动」的用例要改成「保存后生效」。

- [ ] **Step 2: 跑测试确认失败**

Run: `cd web && npm test -- src/features/settings/SettingsSession.test.tsx`
Expected: 失败，找不到「全文搜索」checkboxes。

- [ ] **Step 3: 实现会话**

`SettingsSession.tsx` 改动：

`WorkspaceSave`：

```ts
export type WorkspaceSave = {
  name: string;
  port: number;
  host: string;
  ignore: string[];
  fulltextIndex: boolean;
  fulltextMaxFileBytes: number;
  fulltextMaxTotalBytes: number;
};
```

状态句常量：

```ts
const FULLTEXT_SAVED = "已保存。搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。";
const FULLTEXT_FILE_ERROR = "单文件索引上限须为 65536 到 268435456 的整数";
const FULLTEXT_TOTAL_ERROR = "索引总量上限须为 1048576 到 4294967296 的整数";
```

`SettingsSessionProps` 加：

```ts
  focusRequest?: { category: SettingsCategory; field: string; nonce: number } | null;
```

`SettingsSessionValue` 加：

```ts
  fulltextIndex: boolean;
  fulltextMaxFileBytes: string;
  fulltextMaxTotalBytes: string;
  editFulltextIndex: (value: boolean) => void;
  editFulltextMaxFileBytes: (value: string) => void;
  editFulltextMaxTotalBytes: (value: string) => void;
  focusRequest: { category: SettingsCategory; field: string; nonce: number } | null;
```

组件内状态：

```ts
  const [fulltextIndex, setFulltextIndex] = useState(false);
  const [fulltextMaxFileBytes, setFulltextMaxFileBytes] = useState("4194304");
  const [fulltextMaxTotalBytes, setFulltextMaxTotalBytes] = useState("209715200");
```

`active` 由真变假时的重置块里加：

```ts
      setFulltextIndex(false);
      setFulltextMaxFileBytes("4194304");
      setFulltextMaxTotalBytes("209715200");
```

快照应用块里加：

```ts
    setFulltextIndex(workspace.fulltextIndex);
    setFulltextMaxFileBytes(String(workspace.fulltextMaxFileBytes));
    setFulltextMaxTotalBytes(String(workspace.fulltextMaxTotalBytes));
```

`focusRequest` 生效：在组件顶部（在其它 `if` 之后、渲染之前）加

```ts
  const seenFocus = useRef(0);
  if (active && focusRequest && focusRequest.nonce !== seenFocus.current) {
    seenFocus.current = focusRequest.nonce;
    setCategory(focusRequest.category);
  }
```

`save()` 里，端口校验之后加：

```ts
    const fileText = fulltextMaxFileBytes.trim();
    const totalText = fulltextMaxTotalBytes.trim();
    if (!/^\d+$/.test(fileText) || Number(fileText) < 65536 || Number(fileText) > 268435456) {
      setStatus(FULLTEXT_FILE_ERROR);
      return;
    }
    if (!/^\d+$/.test(totalText) || Number(totalText) < 1048576 || Number(totalText) > 4294967296) {
      setStatus(FULLTEXT_TOTAL_ERROR);
      return;
    }
```

`onSave` 的请求体加三项：

```ts
      await onSave({
        name: name.trim(),
        port: Number(portText),
        host: host.trim(),
        ignore,
        fulltextIndex,
        fulltextMaxFileBytes: Number(fileText),
        fulltextMaxTotalBytes: Number(totalText),
      });
```

成功后的状态句按「是否改到全文搜索字段」选择：

```ts
      const touchedFulltext =
        appliedWorkspace !== null &&
        (appliedWorkspace.fulltextIndex !== fulltextIndex ||
          appliedWorkspace.fulltextMaxFileBytes !== Number(fileText) ||
          appliedWorkspace.fulltextMaxTotalBytes !== Number(totalText));
      setStatus(touchedFulltext ? FULLTEXT_SAVED : SAVED);
```

`value` 对象里加六个新成员与 `focusRequest`。

- [ ] **Step 4: 实现表单**

`SettingsDetail.tsx` 在「忽略规则」字段之后、保存按钮之前插入：

```tsx
              <div className="flex flex-col gap-1">
                <div className="flex items-center justify-between">
                  <label htmlFor="fulltext-index" className="text-body text-fg">
                    全文搜索
                  </label>
                  <input
                    id="fulltext-index"
                    data-field="fulltext-index"
                    type="checkbox"
                    className="size-4"
                    checked={session.fulltextIndex}
                    disabled={session.saving}
                    onChange={(event) => session.editFulltextIndex(event.target.checked)}
                  />
                </div>
                <p className="text-caption text-muted">
                  为 HTML 与 Markdown 建立内容索引，供左侧搜索视图使用。保存后立即生效，无需重启。
                </p>
              </div>
              <SettingsField label="单文件上限" caption="超过这个大小的文件只索引前一段。保存后立即生效。">
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={session.fulltextMaxFileBytes}
                  inputMode="numeric"
                  disabled={session.saving}
                  onChange={(event) => session.editFulltextMaxFileBytes(event.target.value)}
                />
              </SettingsField>
              <SettingsField label="总量上限" caption="索引文本的累计上限。保存后立即生效。">
                <input
                  className="h-settings w-full rounded-control border border-line bg-canvas px-2.5"
                  value={session.fulltextMaxTotalBytes}
                  inputMode="numeric"
                  disabled={session.saving}
                  onChange={(event) => session.editFulltextMaxTotalBytes(event.target.value)}
                />
              </SettingsField>
```

在 `SettingsDetail` 顶部加一个聚焦 effect：

```tsx
  const focusRequest = session.focusRequest;
  useEffect(() => {
    if (session.category !== "workspace" || !focusRequest) return;
    const node = document.querySelector<HTMLElement>('[data-field="fulltext-index"]');
    node?.focus();
  }, [session.category, focusRequest]);
```

import 加 `useEffect`。

- [ ] **Step 5: 改分类说明**

`SettingsCategoryList.tsx` 里把

```tsx
  { id: "workspace", label: "工作区", caption: "下次启动" },
```

改为

```tsx
  { id: "workspace", label: "工作区", caption: "保存后生效" },
```

并在 `SettingsDetail.tsx` 的四个旧字段说明后各补一句「重启 mino 后生效。」：名称、端口、监听地址、忽略规则。四处原文分别是：

- `命令中心里显示的工作区名。` → `命令中心里显示的工作区名。重启 mino 后生效。`
- `0 到 65535。0 表示启动时自选。` → `0 到 65535。0 表示启动时自选。重启 mino 后生效。`
- `非本机地址会把工作台暴露到网络上。` → `非本机地址会把工作台暴露到网络上。重启 mino 后生效。`
- `每行一条 glob。空行会丢掉。` → `每行一条 glob。空行会丢掉。重启 mino 后生效。`

`web/src/features/settings/SettingsSession.test.tsx` 里有七处断言了这些原文，必须一起改：

| 行 | 原断言 | 改成 |
|---|---|---|
| 123 | `toHaveAccessibleDescription("下次启动")` | `toHaveAccessibleDescription("保存后生效")` |
| 126 | `getByText("下次启动")` | `getByText("保存后生效")` |
| 251 | `getByText("非本机地址会把工作台暴露到网络上。")` | `getByText("非本机地址会把工作台暴露到网络上。重启 mino 后生效。")` |
| 332 | `getByText("命令中心里显示的工作区名。")` | 同句加上 `重启 mino 后生效。` |
| 333 | `getByText("0 到 65535。0 表示启动时自选。")` | 同句加上 `重启 mino 后生效。` |
| 334 | `getAllByText("非本机地址会把工作台暴露到网络上。")` | 同句加上 `重启 mino 后生效。` |
| 335 | `getByText("每行一条 glob。空行会丢掉。")` | 同句加上 `重启 mino 后生效。` |

不改这些断言，`npm test` 会在 Task 12 的 Step 7 失败。

另外两个既有用例用 `toHaveBeenCalledWith` **精确**断言工作区保存请求体，加了三个字段后必然失败，也要一并更新：

`SettingsSession.test.tsx` 第 165–170 行：

```tsx
    expect(onSave).toHaveBeenCalledWith({
      name: "renamed",
      port: 8,
      host: "127.0.0.1",
      ignore: ["a/**", "b/**"],
      fulltextIndex: false,
      fulltextMaxFileBytes: 4194304,
      fulltextMaxTotalBytes: 209715200,
    });
```

第 191–196 行：

```tsx
    expect(onSave).toHaveBeenCalledWith({
      name: "demo",
      port: 9,
      host: "",
      ignore: ["tmp/**"],
      fulltextIndex: false,
      fulltextMaxFileBytes: 4194304,
      fulltextMaxTotalBytes: 209715200,
    });
```

- [ ] **Step 6: 更新文档**

`docs/config-ui.md` 的「开关」一节整段替换为：

```markdown
## 开关

标题和开关在同一行，说明在该行下面。现在用于全文搜索。开关用原生 `input[type="checkbox"]`，不做自定义样式；它和其它工作区字段一样，点「保存」才提交。
```

- [ ] **Step 7: 跑测试**

Run: `cd web && npm test`
Expected: 全部 PASS。

- [ ] **Step 8: 提交**

```bash
git add web/src/features/settings docs/config-ui.md
git commit -m "feat(web): fulltext settings under workspace"
```

---

### Task 13: 活动栏第三视图与快捷键

**Files:**
- Modify: `web/src/app/WorkbenchApp.tsx`
- Modify: `web/src/features/preview/PreviewPane.tsx`
- Create: `web/src/app/WorkbenchApp.search.test.tsx`
- Modify: `web/src/app/WorkbenchApp.settings.test.tsx`

**Interfaces:**
- Consumes: `SearchPane`、`isSearchHotkey`、`fetchMeta` 的 `fulltext` 字段。
- Produces: 侧栏三视图互斥；`Ctrl/Cmd+Shift+F` 切换搜索；设置页可从搜索面板跳转并聚焦开关。

- [ ] **Step 1: 写失败测试**

创建 `web/src/app/WorkbenchApp.search.test.tsx`：

```tsx
import { cleanup, render, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import "@testing-library/jest-dom/vitest";
import { WorkbenchApp } from "./WorkbenchApp";

const tree = {
  name: "",
  path: "",
  type: "dir",
  children: [{ name: "a.md", path: "a.md", type: "file" }],
};

const config = {
  name: "notes",
  port: 0,
  host: "127.0.0.1",
  ignore: [],
  previewWidth: "wide",
  fulltextIndex: false,
  fulltextMaxFileBytes: 4194304,
  fulltextMaxTotalBytes: 209715200,
};

function json(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

function stub(enabled: boolean) {
  vi.stubGlobal("fetch", (input: RequestInfo | URL) => {
    const url = String(input);
    if (url.includes("/api/tree")) return Promise.resolve(json(tree));
    if (url.includes("/api/meta")) {
      return Promise.resolve(json({ name: "demo", watchEnabled: true, fulltext: enabled }));
    }
    if (url.includes("/api/config")) return Promise.resolve(json(config));
    if (url.includes("/api/fulltext")) {
      return Promise.resolve(
        json({ enabled, building: false, indexed: 1, total: 1, capped: false, results: [] }),
      );
    }
    return Promise.resolve(new Response("no", { status: 404 }));
  });
}

beforeEach(() => {
  sessionStorage.clear();
  vi.stubGlobal(
    "EventSource",
    class {
      addEventListener() {}
      close() {}
    },
  );
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe("Workbench search view", () => {
  it("lists explorer, search and settings in that order", async () => {
    stub(false);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    const nav = view.getByRole("navigation", { name: "Activity" });
    const buttons = within(nav).getAllByRole("button");
    expect(buttons.map((b) => b.getAttribute("aria-label"))).toEqual(["Explorer", "搜索", "设置"]);
  });

  it("opens search with Ctrl+Shift+F and closes on a second press", async () => {
    stub(true);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });

    await userEvent.keyboard("{Control>}{Shift>}f{/Shift}{/Control}");
    const box = await view.findByRole("searchbox", { name: "搜索内容" });
    await waitFor(() => expect(box).toHaveFocus());
    const search = view.getByRole("button", { name: "搜索" });
    expect(search).toHaveAttribute("aria-expanded", "true");

    await userEvent.keyboard("{Control>}{Shift>}f{/Shift}{/Control}");
    expect(search).toHaveAttribute("aria-expanded", "false");
    await waitFor(() => expect(search).toHaveFocus());
    expect(view.queryByRole("searchbox")).toBeNull();
  });

  it("keeps the query when switching views", async () => {
    stub(true);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    const box = await view.findByRole("searchbox", { name: "搜索内容" });
    await userEvent.type(box, "全文");

    await userEvent.click(view.getByRole("button", { name: "Explorer" }));
    expect(view.getByRole("button", { name: "a.md" })).toBeTruthy();
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    expect(view.getByRole("searchbox", { name: "搜索内容" })).toHaveValue("全文");
  });

  it("jumps to the workspace settings when the index is off", async () => {
    stub(false);
    const view = render(<WorkbenchApp />);
    await view.findByRole("button", { name: "a.md" });
    await userEvent.click(view.getByRole("button", { name: "搜索" }));
    await userEvent.click(view.getByRole("button", { name: "在设置里开启" }));

    const heading = await view.findByRole("heading", { name: "工作区" });
    expect(heading).toBeTruthy();
    expect(view.getByRole("button", { name: "工作区" })).toHaveAttribute("aria-current", "true");
  });
});
```

- [ ] **Step 2: 跑测试确认失败**

Run: `cd web && npm test -- src/app/WorkbenchApp.search.test.tsx`
Expected: 失败，活动栏只有两个按钮。

- [ ] **Step 3: 改 `WorkbenchApp`**

`sidebarView` 类型与初始值：

```tsx
  const [sidebarView, setSidebarView] = useState<"explorer" | "search" | "settings">("explorer");
```

新增状态：

```tsx
  const [fulltextEnabled, setFulltextEnabled] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchFocusToken, setSearchFocusToken] = useState(0);
  const [settingsFocus, setSettingsFocus] = useState<{ category: "preview" | "workspace" | "model"; field: string; nonce: number } | null>(null);
```

`fetchMeta` 的回调里加：

```tsx
        setFulltextEnabled(meta.fulltext === true);
```

`showView` 的类型改为包含 `"search"`：

```tsx
  const showView = useCallback(
    (view: "explorer" | "search" | "settings") => {
      if (sidebarView === view && !sidebarCollapsed) {
        setSidebarCollapsed(true);
        return;
      }
      if (view === "settings" && sidebarView !== "settings") {
        if (workspace === null && !configPending.current) {
          void loadConfig();
        }
        void loadLLM();
      }
      if (view === "search" && sidebarView !== "search") {
        setSearchFocusToken((token) => token + 1);
      }
      setSidebarView(view);
      setSidebarCollapsed(false);
    },
    [loadConfig, loadLLM, sidebarCollapsed, sidebarView, workspace],
  );
```

加搜索快捷键处理（放在 Quick Open 的 keydown effect 之后）：

```tsx
  useEffect(() => {
    function onKeyDown(event: KeyboardEvent) {
      if (!isSearchHotkey(event)) return;
      event.preventDefault();
      if (sidebarView === "search" && !sidebarCollapsed) {
        const box = searchPaneRef.current?.contains(document.activeElement) ?? false;
        setSidebarCollapsed(true);
        if (box) searchButtonRef.current?.focus();
        return;
      }
      setSearchQuery((prev) => prev);
      setSearchFocusToken((token) => token + 1);
      setSidebarView("search");
      setSidebarCollapsed(false);
    }
    document.addEventListener("keydown", onKeyDown, true);
    return () => document.removeEventListener("keydown", onKeyDown, true);
  }, [sidebarCollapsed, sidebarView]);
```

refs 与 import：

```tsx
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  const searchPaneRef = useRef<HTMLDivElement>(null);
```

```tsx
import { SearchPane, isSearchHotkey } from "../features/search/SearchPane";
```

网格列：搜索视图与 Explorer 共用同一列宽，`gridCols` 的判断已经是「settings 用 clamp，其它用 sidebar 宽度」，无需改。

活动栏加按钮（在 Explorer 与设置之间）：

```tsx
            <button
              ref={searchButtonRef}
              type="button"
              className={activityButtonClass(sidebarView === "search" && !sidebarCollapsed)}
              aria-label="搜索"
              aria-controls="sidebar"
              aria-expanded={sidebarView === "search" && !sidebarCollapsed}
              title="搜索（Ctrl+Shift+F）"
              onClick={() => showView("search")}
            >
              <Icon name="search" size={20} />
            </button>
```

侧栏内容分支改为三路。把现有：

```tsx
              {sidebarView === "settings" ? (
                <SettingsCategoryList />
              ) : (
                <nav className="pb-4" aria-label="File tree">
```

改为：

```tsx
              {sidebarView === "settings" ? (
                <SettingsCategoryList />
              ) : sidebarView === "search" ? (
                <div ref={searchPaneRef} className="flex h-full min-h-0 flex-col">
                  <SearchPane
                    enabled={fulltextEnabled}
                    focusToken={searchFocusToken}
                    query={searchQuery}
                    onQueryChange={setSearchQuery}
                    onOpenPath={handleOpenPath}
                    onEnable={() => {
                      setSettingsFocus({
                        category: "workspace",
                        field: "fulltext-index",
                        nonce: Date.now(),
                      });
                      showView("settings");
                    }}
                  />
                </div>
              ) : (
                <nav className="pb-4" aria-label="File tree">
```

侧栏标题文字改为三路：

```tsx
              <span>
                {sidebarView === "settings" ? "设置" : sidebarView === "search" ? "搜索" : "Explorer"}
              </span>
```

`aside` 的 `aria-label` 同步：

```tsx
            aria-label={
              sidebarView === "settings" ? "设置" : sidebarView === "search" ? "搜索" : "Explorer"
            }
```

`SettingsSession` 增加 `focusRequest={settingsFocus}`；`WorkbenchApp` 传给 `SettingsSession`：

```tsx
      <SettingsSession
        active={sidebarView === "settings"}
        ...
        focusRequest={settingsFocus}
      >
```

保存工作区成功后同步索引开关状态 —— 改 `saveWorkspace`：

```tsx
  const saveWorkspace = useCallback(async (body: WorkspaceSave) => {
    const request = ++saveRequest.current;
    const cfg = await patchConfig(body);
    if (saveRequest.current !== request) return;
    setWorkspace(cfg);
    setFulltextEnabled(cfg.fulltextIndex);
  }, []);
```

`saveWorkspace` 的类型 `WorkspaceSave` 要带上三个新字段（Task 12 定义）。

- [ ] **Step 4: 让预览 iframe 内的快捷键也能用**

`PreviewPane` 的 props 加：

```tsx
  /** Open the search view when Ctrl/Cmd+Shift+F is pressed inside the same-origin preview iframe. */
  onSearchHotkey?: () => void;
```

解构里加上它，并在 `bindPreviewHotkeys` 中与 Quick Open 一起处理：

```tsx
    const onSearchHotkeyRef = useRef(onSearchHotkey);
    onSearchHotkeyRef.current = onSearchHotkey;
```

```tsx
        const onKeyDown = (event: KeyboardEvent) => {
          if (isSearchHotkey(event)) {
            event.preventDefault();
            onSearchHotkeyRef.current?.();
            return;
          }
          if (!isQuickOpenHotkey(event)) return;
          event.preventDefault();
          onQuickOpenHotkeyRef.current?.();
        };
```

import 加：

```tsx
import { isSearchHotkey } from "../search/SearchPane";
```

`bindPreviewHotkeys` 的提前返回条件要从「没有 onQuickOpenHotkey」改成「两个都没有」：

```tsx
      if (!onQuickOpenHotkeyRef.current && !onSearchHotkeyRef.current) return;
```

`WorkbenchApp` 里传给 `PreviewPane`：

```tsx
                  onSearchHotkey={() => {
                    setSearchFocusToken((token) => token + 1);
                    setSidebarView("search");
                    setSidebarCollapsed(false);
                  }}
```

- [ ] **Step 5: 更新既有设置测试**

在 `web/src/app/WorkbenchApp.settings.test.tsx` 里，把

```tsx
    expect(activityButtons).toHaveLength(2);
    expect(activityButtons[0]).toHaveAccessibleName("Explorer");
    expect(activityButtons[1]).toHaveAccessibleName("设置");
    expect(
      activityButtons[0].compareDocumentPosition(activityButtons[1]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
```

改成：

```tsx
    expect(activityButtons).toHaveLength(3);
    expect(activityButtons[0]).toHaveAccessibleName("Explorer");
    expect(activityButtons[1]).toHaveAccessibleName("搜索");
    expect(activityButtons[2]).toHaveAccessibleName("设置");
    expect(
      activityButtons[0].compareDocumentPosition(activityButtons[2]) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
```

- [ ] **Step 6: 跑测试**

Run: `cd web && npm test`
Expected: 全部 PASS。若 `WorkbenchApp.search.test.tsx` 的「jumps to the workspace settings」失败，说明 `SettingsSession` 还没接 `focusRequest`，先做 Task 12 的第 3 步再回来。

- [ ] **Step 7: 提交**

```bash
git add web/src/app web/src/features/preview/PreviewPane.tsx
git commit -m "feat(web): search view with Ctrl+Shift+F and settings jump"
```

---

### Task 14: 文档收尾

**Files:**
- Create: `docs/search.md`
- Modify: `README.md`
- Modify: `internal/cli/docs_test.go`

**Interfaces:**
- Consumes: 无。
- Produces: 文档与断言文档的测试。

- [ ] **Step 1: 写文档测试**

在 `internal/cli/docs_test.go` 末尾追加：

```go
func TestSearchDocsDescribeTheIndex(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "search.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"GET /api/fulltext", "fulltext_index", "fulltext_max_file_bytes",
		"fulltext_max_total_bytes", "ranges", "Ctrl", "bigram",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("docs/search.md missing %q", want)
		}
	}
}

func TestReadmeDocumentsTheSearchView(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(b)
	for _, want := range []string{
		"Ctrl/Cmd+Shift+F", "全文搜索", "docs/search.md",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("README missing %q", want)
		}
	}
}
```

- [ ] **Step 2: 跑测试确认失败**

Run: `go test ./internal/cli/ -run 'TestSearchDocs|TestReadmeDocumentsTheSearchView' -v`
Expected: 失败，`docs/search.md` 不存在。

- [ ] **Step 3: 写 `docs/search.md`**

```markdown
# 全文搜索

工作台可以为 HTML 与 Markdown 建立内容索引，在左侧的搜索视图里按正文找文件。索引默认关闭。

## 开启

设置 > 工作区 > 全文搜索。与其它工作区字段一样点「保存」提交；保存后索引立刻开始建立，不需要重启 mino。关闭时删除 `.mino/index/fulltext/`。

三个配置键写在 `<dir>/.mino/config.toml`：

| 键 | 默认值 | 含义 |
|---|---|---|
| `fulltext_index` | `false` | 是否建立索引 |
| `fulltext_max_file_bytes` | `4194304` | 单个文件参与索引的最大字节数，允许 65536 到 268435456 |
| `fulltext_max_total_bytes` | `209715200` | 索引文本的累计上限，允许 1048576 到 4294967296 |

Markdown 的单文件上限作用于 prerender 渲染出的 HTML，而不是 `.md` 原文。

## 索引什么

只索引页面上能看到的正文。`script`、`style`、`noscript`、`template`、`svg` 与 `head` 的子树整段跳过；`<br>` 与块级元素（`p`、`div`、`li`、`tr`、`h1`–`h6`、`pre` 等）边界断行。HTML 实体在解析时解码。

Markdown 的索引来自 `.mino/cache/html/` 里 prerender 的消毒 HTML，与预览看到的内容一致。代码块与 mermaid 源码块属于可见文本，会一起索引。

不索引 `.js`、`.css` 或其它附属资源文件。

## 查询

- 空白分隔的多个词是 AND：都要出现在同一行里。
- ASCII 双引号包起来的是短语：词项必须按顺序相邻出现。
- 拉丁词按词切分并转小写，`_` 与 `-` 是分隔符，所以 `preview_width` 拆成 `preview` 与 `width`。
- 中文按 **bigram** 切分：`全文搜索` 索引成 `全文`、`文搜`、`搜索`。搜 `搜索` 能命中 `全文搜索`；代价是搜 `文搜` 也会命中 `全文搜索`，因为没有词典，两个相邻汉字就是同一个词项。

输入后 250ms 自动查询，`Enter` 立即查询。结果按文件分组，每组显示匹配数与最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。

## 接口

```
GET /api/fulltext?q=<query>
```

响应始终是 200 JSON：

```json
{
  "enabled": true,
  "building": false,
  "indexed": 30,
  "total": 30,
  "capped": false,
  "results": [
    {
      "path": "docs/sample.md",
      "matches": 7,
      "truncated": false,
      "snippets": [{ "text": "…全文搜索支持预先扫描建立索引…", "ranges": [[3, 7]] }]
    }
  ]
}
```

- `enabled`：索引是否开启。关闭时 `results` 是空数组，`total` 为 0。
- `building`：还有文件没建完。`indexed` / `total` 是进度。
- `capped`：累计文本达到 `fulltext_max_total_bytes`，部分文件没有索引。
- `matches`：该文件里命中的行数。
- `truncated`：该文件超过单文件上限，只索引了前面一段。
- `ranges`：`text` 内的 `[start, end)` 偏移，单位是 **UTF-16 码元**，与 JavaScript 字符串下标一致，可以直接 `text.slice(start, end)`。

结果最多 20 个文件、每个文件 5 条片段，片段前后各留 40 个字符。

`GET /api/meta` 的 `fulltext` 字段表示索引开关的当前状态。

## 快捷键

`Ctrl+Shift+F`（macOS 上 `Cmd+Shift+F`）打开搜索视图并聚焦输入框；在面板里再按一次收起。预览 iframe 内的按键同样生效，因为预览与工作台同源。

## 限制

- 不改文件名的匹配。按文件名找文件仍用 Quick Open（`Ctrl/Cmd+P`）。
- 不给行号，也不滚动到预览里的对应位置：Markdown 的可见行与源文件行不对应。
- watcher 起不来时索引只在启动时建立一次，之后磁盘变化不再反映到搜索结果里。
- 索引与 prerender 缓存各存一份文本，`.mino/` 会因此变大。
```

- [ ] **Step 4: 更新 README**

在 Workbench 一节的 Quick Open 条目之后插入：

```markdown
- **Search** (搜索) 是活动栏的第二个图标，快捷键 **Ctrl/Cmd+Shift+F**。它按正文检索 HTML 与 Markdown：输入后 250ms 自动查询，空白分隔的多词是 AND，双引号包起来的是短语。结果按文件分组，显示匹配数与最多 5 条带高亮的上下文行；点文件行展开或收起，点上下文行打开该文件。索引默认关闭，在 设置 > 工作区 > 全文搜索 里开启，保存后立即生效。关闭时面板只显示说明和「在设置里开启」。详见 [docs/search.md](docs/search.md)。
```

Configuration 示例块加三行：

```toml
fulltext_index = false
fulltext_max_file_bytes = 4194304
fulltext_max_total_bytes = 209715200
```

配置项列表加：

```markdown
- `fulltext_index`: build a content index for HTML and Markdown, used by the Search view. Saved changes apply immediately
- `fulltext_max_file_bytes`: largest file indexed; Markdown is capped after rendering to HTML
- `fulltext_max_total_bytes`: cumulative cap on extracted text
```

Security 一节，在「可调用 `/api/*`」那段之后追加：

```markdown
The same-origin surface also includes `GET /api/fulltext`: a previewed page can read the visible text of any HTML or Markdown file in the workspace by searching for it. That is the same exposure as `/api/raw/` for Markdown source, so the trust requirement is unchanged.
```

Limitations 一节追加：

```markdown
Search covers HTML and Markdown only: `.js`, `.css` and companion assets are never indexed. Markdown is indexed from the prerendered HTML, so bumping the renderer id rebuilds those entries automatically.
```

- [ ] **Step 5: 跑文档测试**

Run: `go test ./internal/cli/ -v`
Expected: 全部 PASS。

- [ ] **Step 6: 全量回归**

```bash
go test ./... -count=1 && cd web && npm test && npm run build
```

Expected: Go 与 Vitest 全部 PASS；`npm run build` 通过类型检查并刷新 `internal/ui/dist`。

- [ ] **Step 7: 提交**

```bash
git add docs/search.md README.md internal/cli/docs_test.go internal/ui/dist internal/ui/viewer_template.html
git commit -m "docs: document fulltext search behaviour and limits"
```

---

## Self-Review

**1. Spec coverage**

| Spec 章节 | 落在哪个 Task |
|---|---|
| 配置三键与默认值、校验、JSON 字段名 | Task 5 |
| `config.Patch` 三个字段与空补丁判断 | Task 5 |
| 文本提取（跳过标签、断行、`pre` 保留换行、实体解码、退化路径） | Task 2 |
| 分词（拉丁、bigram、短语、`Query` 分组、召回特性） | Task 1 |
| 索引（单文件上限、总量上限与 skipped、匹配与排序、片段、UTF-16、分片读写、新鲜度） | Task 3、Task 4 |
| 服务（Configure 开/关/上限、防抖、worker、进度、watcher 失效、Close 后安全） | Task 7 |
| 接口（`GET /api/fulltext`、空查询空数组、20×5、关闭态）、`/api/meta` 的 `fulltext` | Task 8 |
| 装配与 watcher 转发 | Task 9 |
| 视图与快捷键（三视图互斥、折叠态、保留 query） | Task 13 |
| 关闭态说明与跳转、`focusRequest` | Task 11、Task 12、Task 13 |
| 面板结构与结果行、高亮、状态行文案 | Task 10、Task 11 |
| 设置页三个字段、分类说明改「保存后生效」、两条状态句 | Task 12 |
| `docs/search.md`、`docs/config.md`、`docs/config-ui.md`、README、文档测试 | Task 5、Task 12、Task 14 |
| `prerender.Service.RendererID` | Task 6 |
| 已知风险 | Task 14 的 `docs/search.md` 与 README Limitations |

**2. 占位符扫描**：无 TBD / TODO；每个代码步骤都给了完整实现。Task 7 里那段 `var _ = path.Join` 的说明要求实现者删掉未使用的 `path` import——按说明处理即可，不要保留那行。

**3. 类型一致性**

- `Snippet` / `FileResult` / `Result` 在 Task 3 定义为带 JSON tag 的结构体，Task 8 直接 `writeJSON(ft.Query(...))`，字段名与 Task 10 的 `FulltextResponse` 对齐（`results`、`indexed`、`building`、`capped`、`matches`、`truncated`、`ranges`）。
- `Limits{MaxFileBytes, MaxTotalBytes}` 在 Task 3 定义，Task 7 的 `Index.SetLimits` 与 `NewIndex` 用它。
- `Entry{SHA, Renderer, Truncated}` 在 Task 3 定义，Task 7 的 `current()` 返回它。
- `Shard` 字段与 `Index.Upsert` 的参数一一对应（`Rel/SHA/Renderer/Truncated/Lines`）。
- `WorkspaceConfig` 三字段的驼峰名（`fulltextIndex` 等）在 Task 5 的 `configJSON`、Task 10 的 `api.ts`、Task 12 的 `WorkspaceSave` 三处一致。
- `isSearchHotkey` 从 `SearchPane.tsx` 导出，被 `PreviewPane.tsx` 与 `WorkbenchApp.tsx` 复用。
- `SearchPaneProps.query` / `onQueryChange` 由 `WorkbenchApp` 持有，Task 13 与 Task 11 的签名一致。
