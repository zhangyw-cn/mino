# 全文搜索跳到预览行并短暂高亮 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 点击全文搜索的一条片段时，打开该文件，在预览里滚到这一次出现的可见正文行，整行浅底、命中词再加深，1.6 秒后撤掉颜色。

**Architecture:** 查询结果给每条片段加上 `loc`（提取行下标、整行正文、整行上的 UTF-16 命中区间）。父页面用与 `Extract` 相同的规则走预览 iframe 的 DOM，对上 `loc.text` 后用 CSS Custom Highlight 上色并滚动。不新增 `postMessage`，不改分片，不往正文里插标签。

**Tech Stack:** Go（`internal/fulltext`）、React 19、TypeScript、Vitest、Testing Library、jsdom。运行中的 mino 读 `internal/ui/dist`，最后要 `npm run build`。

**Spec:** `docs/superpowers/specs/2026-12-09-search-jump-highlight-design.md`

## Global Constraints

- Markdown 与 HTML 都定位。定位身份是 `Extract` 的可见正文行，不是源文件行号。
- 只有片段按钮的 click 会定位。Enter 走按钮默认激活，从而触发同一次 click。`loc` 为空时只调用 `onOpenPath(path)`。
- 文件行点击仍只展开或收起。文件行上的 Enter 仍只调用 `onOpenPath(path)`，停在预览顶部。
- 同一文件已经显示时不重新加载（现有 `decidePreviewAction` 的 `skip`）。
- 行顶对齐到每一层可滚动祖先的可视区上沿往下 44px，最后同样滚动 iframe 的 window。
- 整行底色 `color-mix(in srgb, var(--mino-accent, #4493f8) 15%, transparent)`。命中词是同一颜色的 35%。从铺上色开始 1600ms 后撤掉。
- 没有 `CSS.highlights` 时仍打开祖先 `details` 并滚动，不上色。文本对不上、行号超出、`#content` 缺失、跨源文档时不滚动、不上色、不弹错误。
- 折叠的 `details` 仍要走完子树。找到行之后再把祖先 `details` 的 `open` 设为 true。
- 不等待代码高亮、公式或 mermaid。显示路径用现有 `displayedPath`，不用 iframe 地址栏。
- `loc.line` 从 0 开始，JSON 不省略 0。`loc.ranges` 是空数组而不是 `null`。侧栏的 `text` 和 `ranges` 保持窗口语义。
- 界面与文档文案用简体中文。

## File Structure

- `internal/fulltext/index.go` — `LineLoc`，查询时在排序前写入行号和整行 UTF-16 区间。
- `internal/fulltext/index_test.go` — 行号、排序、窗口与整行区间、JSON 零值。
- `web/src/lib/fulltext.ts` — 解析 `loc`。不合法则 `loc: null`，片段保留。
- `web/src/lib/fulltext.test.ts` — 解析规则。
- `web/src/lib/search-locate.ts` — 可见行遍历、Range 映射、滚动、铺色、1600ms 清除。不依赖 React。
- `web/src/lib/search-locate.test.ts` — 与 `extract_test.go` 对齐的夹具，以及滚动和高亮。
- `web/src/features/search/SearchPane.tsx` — 片段激活时交出 `loc`。
- `web/src/features/search/SearchPane.test.tsx` — 片段与文件行的打开分流。
- `web/src/app/WorkbenchApp.tsx` — 打开文件并保存 `{ path, loc, nonce }`。
- `web/src/features/preview/PreviewPane.tsx` — `displayedPath` 对齐后执行一次定位。
- `web/src/features/preview/PreviewPane.test.tsx` — 就绪时机、不重载、序号、失败。
- `docs/search.md` — 跳转、`loc`、失败时的行为。
- `docs/superpowers/specs/2026-12-09-search-jump-highlight-design.md` — 状态改为 Approved。
- `internal/ui/dist/` — `npm run build` 的产物。

---

### Task 1: 查询结果带上 loc

**Files:**
- Modify: `internal/fulltext/index.go`
- Test: `internal/fulltext/index_test.go`

**Interfaces:**
- Consumes: `matchLine(line string, groups [][]string) ([]span, bool)`，`buildSnippet(line string, spans []span) Snippet`，`span{Start, End int}` 是 rune 偏移。
- Produces: `Snippet.Loc` 为 `LineLoc`。JSON 字段 `loc.line`、`loc.text`、`loc.ranges`。`Line` 无 `omitempty`。`Ranges` 是非 nil 切片。`utf16Spans(line string, spans []span) [][2]int` 把 rune 区间换成 UTF-16 码元区间，大于 U+FFFF 的码点占 2。

- [ ] **Step 1: Write the failing test**

在 `internal/fulltext/index_test.go` 的 import 中加上 `"bytes"` 和 `"encoding/json"`。在文件末尾加上：

```go
func TestIndexSnippetLocKeepsExtractLine(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"same", "same"})
	got := x.Query(Query("same"))
	if len(got) != 1 || len(got[0].Snippets) != 2 {
		t.Fatalf("snippets = %+v", got)
	}
	if got[0].Snippets[0].Loc.Line != 0 || got[0].Snippets[1].Loc.Line != 1 {
		t.Fatalf("lines = %d %d", got[0].Snippets[0].Loc.Line, got[0].Snippets[1].Loc.Line)
	}
	if got[0].Snippets[0].Loc.Text != "same" || got[0].Snippets[1].Loc.Text != "same" {
		t.Fatalf("text = %#v", got[0].Snippets)
	}
}

func TestIndexSnippetLocSurvivesHitSort(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"needle", "needle needle"})
	got := x.Query(Query("needle"))
	if len(got) != 1 || len(got[0].Snippets) != 2 {
		t.Fatalf("snippets = %+v", got)
	}
	if got[0].Snippets[0].Loc.Line != 1 {
		t.Fatalf("first snippet line = %d, want 1", got[0].Snippets[0].Loc.Line)
	}
	if got[0].Snippets[1].Loc.Line != 0 {
		t.Fatalf("second snippet line = %d, want 0", got[0].Snippets[1].Loc.Line)
	}
}

func TestIndexSnippetLocKeepsFiveLineIndexes(t *testing.T) {
	x := newTestIndex()
	lines := make([]string, 10)
	for i := range lines {
		lines[i] = fmt.Sprintf("needle %d", i)
	}
	x.Upsert("a.md", "s", "", false, lines)
	got := x.Query(Query("needle"))
	if len(got[0].Snippets) != 5 || got[0].Matches != 10 {
		t.Fatalf("snippets=%d matches=%d", len(got[0].Snippets), got[0].Matches)
	}
	for i, sn := range got[0].Snippets {
		if sn.Loc.Line != i {
			t.Fatalf("snippet %d line = %d", i, sn.Loc.Line)
		}
	}
}

func TestIndexSnippetLocRangesCoverWholeLine(t *testing.T) {
	x := newTestIndex()
	line := "needle" + strings.Repeat("-", 600) + "needle"
	x.Upsert("a.md", "s", "", false, []string{line})
	got := x.Query(Query("needle"))
	sn := got[0].Snippets[0]
	if len([]rune(sn.Text)) > 2*snippetContext+6+2 {
		t.Fatalf("window grew: %q", sn.Text)
	}
	if len(sn.Ranges) != 1 {
		t.Fatalf("window ranges = %v", sn.Ranges)
	}
	if sn.Loc.Text != line {
		t.Fatalf("loc text = %q", sn.Loc.Text)
	}
	if len(sn.Loc.Ranges) != 2 || sn.Loc.Ranges[0] != [2]int{0, 6} || sn.Loc.Ranges[1] != [2]int{606, 612} {
		t.Fatalf("loc ranges = %v", sn.Loc.Ranges)
	}
	if sn.Loc.Ranges == nil {
		t.Fatal("nil ranges marshal as null")
	}
}

func TestIndexSnippetLocUTF16AndPrefix(t *testing.T) {
	x := newTestIndex()
	x.Upsert("emoji.md", "s", "", false, []string{"😀全文搜索"})
	x.Upsert("code.md", "s", "", false, []string{"preview width"})
	x.Upsert("db.md", "s", "", false, []string{"数据库连接池"})
	emoji := x.Query(Query("搜索"))
	if emoji[0].Snippets[0].Loc.Ranges[0] != [2]int{4, 6} {
		t.Fatalf("emoji ranges = %v", emoji[0].Snippets[0].Loc.Ranges)
	}
	code := x.Query(Query("previ"))
	if code[0].Path != "code.md" || code[0].Snippets[0].Loc.Ranges[0] != [2]int{0, 7} {
		t.Fatalf("prefix = %+v", code)
	}
	db := x.Query(Query("库"))
	if db[0].Path != "db.md" || db[0].Snippets[0].Loc.Ranges[0] != [2]int{2, 3} {
		t.Fatalf("single CJK = %+v", db[0].Snippets[0].Loc)
	}
}

func TestIndexSnippetLocJSONKeepsZero(t *testing.T) {
	x := newTestIndex()
	x.Upsert("a.md", "s", "", false, []string{"same"})
	got := x.Query(Query("same"))
	raw, err := json.Marshal(got[0].Snippets[0])
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte(`"line":0`)) {
		t.Fatalf("json = %s", raw)
	}
}
```

- [ ] **Step 2: Run test to verify it fails**

Run: `go test ./internal/fulltext/ -count=1 -run 'TestIndexSnippetLoc'`

Expected: FAIL。`Snippet` 还没有 `Loc` 字段，编译失败。

- [ ] **Step 3: Write minimal implementation**

在 `internal/fulltext/index.go` 的 `Snippet` 结构体旁改成：

```go
// LineLoc identifies one extracted visible line and the hit ranges on that
// whole line. Ranges are UTF-16 code units into Text.
type LineLoc struct {
	Line   int      `json:"line"`
	Text   string   `json:"text"`
	Ranges [][2]int `json:"ranges"`
}

// Snippet is one highlighted line of context. Ranges are UTF-16 code-unit
// offsets into Text, so the browser can slice it directly.
type Snippet struct {
	Text   string   `json:"text"`
	Ranges [][2]int `json:"ranges"`
	Loc    LineLoc  `json:"loc"`
}
```

把查询循环里的 `for _, line := range d.lines` 换成带下标的循环，并在 `buildSnippet` 之后写入 `Loc`，这一步必须发生在 `sort.SliceStable` 之前：

```go
for lineIndex, line := range d.lines {
	spans, ok := matchLine(line, groups)
	if !ok {
		continue
	}
	matched++
	occurrences += len(spans)
	snippet := buildSnippet(line, spans)
	snippet.Loc = LineLoc{Line: lineIndex, Text: line, Ranges: utf16Spans(line, spans)}
	hits = append(hits, lineHit{snippet: snippet, count: len(spans)})
}
```

在 `buildSnippet` 后面加上：

```go
// utf16Spans converts rune spans into UTF-16 code-unit spans on the whole line.
// A rune above U+FFFF takes two units. The result is never nil.
func utf16Spans(line string, spans []span) [][2]int {
	runes := []rune(line)
	offsets := make([]int, len(runes)+1)
	for i, r := range runes {
		step := 1
		if r > 0xFFFF {
			step = 2
		}
		offsets[i+1] = offsets[i] + step
	}
	out := make([][2]int, 0, len(spans))
	for _, s := range spans {
		if s.Start < 0 || s.End > len(runes) || s.End <= s.Start {
			continue
		}
		out = append(out, [2]int{offsets[s.Start], offsets[s.End]})
	}
	return out
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `go test ./internal/fulltext/ -count=1`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add internal/fulltext/index.go internal/fulltext/index_test.go
git commit -m "$(cat <<'EOF'
feat(fulltext): attach a line location to each snippet

EOF
)"
```

---

### Task 2: 前端解析 loc

**Files:**
- Modify: `web/src/lib/fulltext.ts`
- Test: `web/src/lib/fulltext.test.ts`

**Interfaces:**
- Consumes: 现有 `toRanges(value: unknown): [number, number][]`。它丢掉非二元组、非有限数和 `end <= start` 的项。
- Produces:

```ts
export type LineLoc = {
  line: number;
  text: string;
  ranges: [number, number][];
};

export type Snippet = {
  text: string;
  ranges: [number, number][];
  loc: LineLoc | null;
};
```

`toSnippet` 在 `loc` 不是对象、`line` 不是大于等于 0 的整数、或 `text` 不是非空字符串时返回 `loc: null`。`loc.ranges` 再丢掉 `end` 大于 `text.length` 的项。全部丢掉时 `loc` 仍在，`ranges` 为 `[]`。

- [ ] **Step 1: Write the failing test**

把 `web/src/lib/fulltext.test.ts` 里 `"drops malformed results and snippets"` 的期望改成带 `loc: null`：

```ts
snippets: [{ text: "x", ranges: [[0, 1]], loc: null }],
```

在 `describe("toFulltextResponse")` 末尾加上：

```ts
it("keeps a valid snippet location", () => {
  const got = toFulltextResponse({
    results: [{
      path: "a.md",
      snippets: [{ text: "窗", ranges: [[0, 1]], loc: { line: 0, text: "窗口外的命中", ranges: [[0, 1], [3, 4]] } }],
    }],
  });
  expect(got.results[0].snippets[0].loc).toEqual({
    line: 0,
    text: "窗口外的命中",
    ranges: [[0, 1], [3, 4]],
  });
});

it("drops an invalid location and keeps the snippet", () => {
  const got = toFulltextResponse({
    results: [{
      path: "a.md",
      snippets: [
        { text: "甲", ranges: [[0, 1]] },
        { text: "乙", ranges: [], loc: { line: -1, text: "乙", ranges: [[0, 1]] } },
        { text: "丙", ranges: [], loc: { line: 1.5, text: "丙", ranges: [[0, 1]] } },
        { text: "丁", ranges: [], loc: { line: 0, text: "", ranges: [[0, 1]] } },
        { text: "戊", ranges: [], loc: { line: 0, text: 1, ranges: [] } },
      ],
    }],
  });
  expect(got.results[0].snippets.map((item) => item.loc)).toEqual([null, null, null, null, null]);
});

it("drops out-of-bounds location ranges and keeps an empty list", () => {
  const got = toFulltextResponse({
    results: [{
      path: "a.md",
      snippets: [{
        text: "窗",
        ranges: [[0, 1]],
        loc: { line: 2, text: "abcd", ranges: [[1, 3], [3, 3], [0, 9], "x"] },
      }],
    }],
  });
  expect(got.results[0].snippets[0].loc).toEqual({ line: 2, text: "abcd", ranges: [[1, 3]] });

  const emptied = toFulltextResponse({
    results: [{
      path: "a.md",
      snippets: [{ text: "窗", ranges: [], loc: { line: 2, text: "abcd", ranges: [[0, 9]] } }],
    }],
  });
  expect(emptied.results[0].snippets[0].loc).toEqual({ line: 2, text: "abcd", ranges: [] });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/lib/fulltext.test.ts`

Expected: FAIL。现有片段断言没有 `loc`，新用例也读不到合法的 `loc`。

- [ ] **Step 3: Write minimal implementation**

在 `web/src/lib/fulltext.ts` 把 `Snippet` 换成上面的类型，并加上 `LineLoc`。`toSnippet` 返回 `loc: toLineLoc((value as { loc?: unknown }).loc)`。加上：

```ts
function toLineLoc(value: unknown): LineLoc | null {
  if (!value || typeof value !== "object") return null;
  const body = value as { line?: unknown; text?: unknown; ranges?: unknown };
  if (typeof body.line !== "number" || !Number.isInteger(body.line) || body.line < 0) return null;
  if (typeof body.text !== "string" || body.text === "") return null;
  const text = body.text;
  const ranges = toRanges(body.ranges).filter(([, end]) => end <= text.length);
  return { line: body.line, text, ranges };
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/lib/fulltext.test.ts`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/fulltext.ts web/src/lib/fulltext.test.ts
git commit -m "$(cat <<'EOF'
feat(web): parse search snippet locations

EOF
)"
```

---

### Task 3: 按 Extract 的规则走到那一行

**Files:**
- Create: `web/src/lib/search-locate.ts`
- Create: `web/src/lib/search-locate.test.ts`

**Interfaces:**
- Consumes: `LineLoc` from `web/src/lib/fulltext.ts`。
- Produces:

```ts
export type SearchLocateRequest = {
  path: string;
  loc: LineLoc;
  nonce: number;
};

export function visibleLines(roots: readonly Node[]): string[];

export type LocatedLine = {
  line: Range;
  hits: Range[];
};

export function locateSearchLine(doc: Document, path: string, loc: LineLoc): LocatedLine | null;
```

`visibleLines` 与 `internal/fulltext/extract.go` 使用同一份跳过表和断行表。Markdown 路径（`/\.md$/i`）只走 `#content` 的子节点；`#content` 不存在返回 `null`。其他路径从 `documentElement` 走。按 UTF-16 码元遍历，不要用 `for...of` 拆开代理对。空白判断与 Go `unicode.IsSpace` 相同。规范化字符串必须 `=== loc.text`，否则返回 `null`。收成一个空格的那段原始空白，Range 覆盖整段；跨文本节点时起点在第一段，终点在最后一段之后。

- [ ] **Step 1: Write the failing test**

创建 `web/src/lib/search-locate.test.ts`：

```ts
import { describe, expect, it } from "vitest";
import { locateSearchLine, visibleLines } from "./search-locate";

function docOf(html: string): Document {
  return new DOMParser().parseFromString(html, "text/html");
}

function linesOf(html: string): string[] {
  return visibleLines([docOf(html).documentElement]);
}

describe("visibleLines", () => {
  it("skips script, style, head, noscript and svg", () => {
    expect(linesOf(`<html><head><title>t</title></head><body>
<script>var secret = "code";</script>
<style>.a{color:red}</style>
<noscript>fallback</noscript>
<svg><text>vector</text></svg>
<p>visible</p></body></html>`)).toEqual(["visible"]);
  });

  it("breaks blocks", () => {
    expect(linesOf("<div>alpha</div><div>beta</div><ul><li>gamma</li><li>delta</li></ul>")).toEqual([
      "alpha",
      "beta",
      "gamma",
      "delta",
    ]);
  });

  it("keeps pre lines and merges other whitespace", () => {
    expect(linesOf("<pre>line one\nline two</pre>")).toEqual(["line one", "line two"]);
    expect(linesOf("<p>hello   world\nnext</p>")).toEqual(["hello world next"]);
  });

  it("reads decoded entities, nbsp, details and table cells", () => {
    expect(linesOf("<p>a &amp; b &lt;c&gt;</p>")).toEqual(["a & b <c>"]);
    expect(linesOf("<p>a\u00a0b</p>")).toEqual(["a b"]);
    expect(linesOf("<details><summary>点击展开</summary>隐藏的正文</details>")).toEqual([
      "点击展开",
      "隐藏的正文",
    ]);
    expect(
      linesOf("<table><caption>表格标题</caption><tr><td>单元格</td></tr></table><select><option>一</option><option>二</option></select>"),
    ).toEqual(["表格标题", "单元格", "一", "二"]);
  });

  it("skips template and iframe and still reads broken markup", () => {
    expect(linesOf("<template>tpl text</template><iframe>fallback text</iframe><p>kept</p>")).toEqual(["kept"]);
    const joined = linesOf("<p>before<div><span>after</p></div></span><<<>").join(" | ");
    expect(joined).toContain("before");
    expect(joined).toContain("after");
  });
});

describe("locateSearchLine", () => {
  it("returns null when the line index or text does not match", () => {
    const doc = docOf("<p>hello</p><p>world</p>");
    expect(locateSearchLine(doc, "a.html", { line: 5, text: "world", ranges: [[0, 5]] })).toBeNull();
    expect(locateSearchLine(doc, "a.html", { line: 1, text: "nope", ranges: [[0, 4]] })).toBeNull();
  });

  it("maps the whole line and the hit onto the live text", () => {
    const doc = docOf("<p>hello world</p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[6, 11]],
    });
    expect(located).not.toBeNull();
    expect(located!.line.toString()).toBe("hello world");
    expect(located!.hits.map((range) => range.toString())).toEqual(["world"]);
  });

  it("covers the raw whitespace that collapsed into one space", () => {
    const doc = docOf("<p>hello   world</p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[5, 6]],
    });
    expect(located!.hits[0].toString()).toBe("   ");
  });

  it("covers a collapsed space that crosses text nodes", () => {
    const doc = docOf("<p>hello <em> world</em></p>");
    const located = locateSearchLine(doc, "a.html", {
      line: 0,
      text: "hello world",
      ranges: [[5, 6]],
    });
    expect(located!.hits[0].toString()).toBe("  ");
  });

  it("ignores text outside #content for markdown and fails when it is missing", () => {
    const doc = docOf('<nav>目录里的字</nav><main id="content"><p>正文</p></main>');
    expect(locateSearchLine(doc, "docs/a.md", { line: 0, text: "正文", ranges: [] })!.line.toString()).toBe("正文");
    expect(locateSearchLine(doc, "docs/a.md", { line: 0, text: "目录里的字", ranges: [] })).toBeNull();
    const bare = docOf("<p>正文</p>");
    expect(locateSearchLine(bare, "docs/a.md", { line: 0, text: "正文", ranges: [] })).toBeNull();
  });

  it("returns a line range and no hits when ranges are empty", () => {
    const doc = docOf("<p>hello</p>");
    const located = locateSearchLine(doc, "a.html", { line: 0, text: "hello", ranges: [] });
    expect(located!.line.toString()).toBe("hello");
    expect(located!.hits).toEqual([]);
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/lib/search-locate.test.ts`

Expected: FAIL。找不到 `./search-locate`。

- [ ] **Step 3: Write minimal implementation**

创建 `web/src/lib/search-locate.ts`，写入下面的遍历。码元循环用下标，不用 `for...of`。

```ts
import type { LineLoc } from "./fulltext";

export type SearchLocateRequest = {
  path: string;
  loc: LineLoc;
  nonce: number;
};

export type LocatedLine = {
  line: Range;
  hits: Range[];
};

const SKIP = new Set(["head", "script", "style", "noscript", "template", "svg", "iframe"]);

const BREAK = new Set([
  "br", "p", "div", "li", "tr", "td", "th", "table", "ul", "ol", "dl", "dt",
  "dd", "pre", "blockquote", "h1", "h2", "h3", "h4", "h5", "h6", "section",
  "article", "header", "footer", "nav", "aside", "main", "figure", "figcaption",
  "hr", "address", "caption", "details", "dialog", "fieldset", "hgroup",
  "legend", "menu", "option", "output", "select", "summary", "textarea",
]);

type RawChar = { node: Text; offset: number; ch: string };

type Unit = {
  ch: string;
  startNode: Text;
  start: number;
  endNode: Text;
  end: number;
};

function isSpace(ch: string): boolean {
  const cp = ch.charCodeAt(0);
  if (
    cp === 0x09 || cp === 0x0a || cp === 0x0b || cp === 0x0c || cp === 0x0d ||
    cp === 0x20 || cp === 0x85 || cp === 0xa0
  ) {
    return true;
  }
  return /\p{Zs}|\p{Zl}|\p{Zp}/u.test(ch);
}

function fields(raw: RawChar[]): { text: string; units: Unit[] } | null {
  let i = 0;
  while (i < raw.length && isSpace(raw[i].ch)) i++;
  if (i >= raw.length) return null;
  const units: Unit[] = [];
  while (i < raw.length) {
    if (isSpace(raw[i].ch)) {
      const start = raw[i];
      let end = raw[i];
      i++;
      while (i < raw.length && isSpace(raw[i].ch)) {
        end = raw[i];
        i++;
      }
      if (i >= raw.length) break;
      units.push({
        ch: " ",
        startNode: start.node,
        start: start.offset,
        endNode: end.node,
        end: end.offset + 1,
      });
      continue;
    }
    const cur = raw[i];
    units.push({
      ch: cur.ch,
      startNode: cur.node,
      start: cur.offset,
      endNode: cur.node,
      end: cur.offset + 1,
    });
    i++;
  }
  if (units.length === 0) return null;
  return { text: units.map((unit) => unit.ch).join(""), units };
}

class LineWalker {
  lines: string[] = [];
  captured: { text: string; units: Unit[] } | null = null;
  private raw: RawChar[] = [];
  private pre = 0;
  private index = 0;

  constructor(private readonly target: number | null = null) {}

  walk(node: Node): void {
    if (this.target !== null && this.captured) return;
    if (node.nodeType === Node.TEXT_NODE) {
      this.text(node as Text);
      return;
    }
    if (node.nodeType !== Node.ELEMENT_NODE) {
      node.childNodes.forEach((child) => this.walk(child));
      return;
    }
    const el = node as Element;
    const name = el.tagName.toLowerCase();
    if (SKIP.has(name)) return;
    const brk = BREAK.has(name);
    if (name === "pre") this.pre++;
    if (brk) this.flush();
    el.childNodes.forEach((child) => this.walk(child));
    if (brk) this.flush();
    if (name === "pre") this.pre--;
  }

  finish(): void {
    this.flush();
  }

  private text(node: Text): void {
    const data = node.data.replaceAll("\u00a0", " ");
    if (this.pre > 0) {
      const parts = data.split("\n");
      let consumed = 0;
      for (let i = 0; i < parts.length; i++) {
        if (i > 0) {
          this.flush();
          consumed += 1;
        }
        this.append(node, consumed, parts[i]);
        consumed += parts[i].length;
      }
      return;
    }
    this.append(node, 0, data);
  }

  private append(node: Text, start: number, value: string): void {
    for (let i = 0; i < value.length; i++) {
      this.raw.push({ node, offset: start + i, ch: value[i] });
    }
  }

  private flush(): void {
    const built = fields(this.raw);
    this.raw = [];
    if (!built) return;
    this.lines.push(built.text);
    if (this.target !== null && this.index === this.target && !this.captured) {
      this.captured = built;
    }
    this.index++;
  }
}

function unitRange(units: Unit[], start: number, end: number): Range {
  const range = units[start].startNode.ownerDocument.createRange();
  range.setStart(units[start].startNode, units[start].start);
  range.setEnd(units[end - 1].endNode, units[end - 1].end);
  return range;
}

export function visibleLines(roots: readonly Node[]): string[] {
  const walker = new LineWalker();
  roots.forEach((node) => walker.walk(node));
  walker.finish();
  return walker.lines;
}

function rootsFor(doc: Document, path: string): Node[] | null {
  if (/\.md$/i.test(path)) {
    const content = doc.querySelector("#content");
    if (!content) return null;
    return Array.from(content.childNodes);
  }
  return [doc.documentElement];
}

export function locateSearchLine(doc: Document, path: string, loc: LineLoc): LocatedLine | null {
  const roots = rootsFor(doc, path);
  if (!roots) return null;
  const walker = new LineWalker(loc.line);
  roots.forEach((node) => walker.walk(node));
  walker.finish();
  const found = walker.captured;
  if (!found || found.text !== loc.text) return null;
  const hits: Range[] = [];
  for (const [start, end] of loc.ranges) {
    if (start < 0 || end > found.units.length || end <= start) continue;
    hits.push(unitRange(found.units, start, end));
  }
  return { line: unitRange(found.units, 0, found.units.length), hits };
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/lib/search-locate.test.ts`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/search-locate.ts web/src/lib/search-locate.test.ts
git commit -m "$(cat <<'EOF'
feat(web): locate a search line in the preview document

EOF
)"
```

---

### Task 4: 滚动、打开 details、短暂高亮

**Files:**
- Modify: `web/src/lib/search-locate.ts`
- Test: `web/src/lib/search-locate.test.ts`

**Interfaces:**
- Consumes: `locateSearchLine(doc, path, loc)` 与 `LocatedLine`。
- Produces:

```ts
export const SEARCH_SCROLL_MARGIN = 44;
export const SEARCH_HIGHLIGHT_MS = 1600;

export function revealSearchLine(
  doc: Document,
  win: Window,
  path: string,
  loc: LineLoc,
): (() => void) | null;
```

成功时打开祖先 `details`，滚动，能用 Highlight API 时注册 `mino-search-line` 与 `mino-search-hit` 并插入 `style[data-mino-search-highlight]`，1600ms 后删除。返回的函数取消计时并立刻清除。失败返回 `null`，不滚动。没有 Highlight API 时仍滚动并打开 `details`。

高亮样式必须是：

```css
::highlight(mino-search-line) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 15%, transparent);
}
::highlight(mino-search-hit) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 35%, transparent);
}
```

可滚动：`overflowY` 为 `auto`、`scroll` 或 `overlay`，且 `scrollHeight > clientHeight`。从最内层祖先开始，`scrollTop += rect.top - ancestorRect.top - 44`，每层之后重新读取 Range 位置。最后 `win.scrollBy(0, rect.top - 44)`。

- [ ] **Step 1: Write the failing test**

在 `web/src/lib/search-locate.test.ts` 的 import 改为从 `vitest` 引入 `afterEach` 和 `vi`，并引入 `revealSearchLine`。在文件末尾加上：

```ts
function rect(top: number): DOMRect {
  return {
    top, left: 0, right: 0, bottom: top, width: 0, height: 0, x: 0, y: top,
    toJSON() { return {}; },
  } as DOMRect;
}

describe("revealSearchLine", () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.useRealTimers();
    document.body.replaceChildren();
    delete (window as Window & { Highlight?: unknown }).Highlight;
    delete (window as Window & { CSS?: unknown }).CSS;
  });

  it("scrolls a nested scroller by the 44px margin without Highlight", () => {
    const scroller = document.createElement("div");
    const page = docOf("<p>hello world</p>");
    const paragraph = page.body.querySelector("p")!;
    scroller.appendChild(paragraph);
    document.body.appendChild(scroller);
    Object.defineProperty(scroller, "scrollHeight", { value: 800 });
    Object.defineProperty(scroller, "clientHeight", { value: 100 });
    vi.spyOn(window, "getComputedStyle").mockImplementation((el) => {
      const overflowY = el === scroller ? "auto" : "visible";
      return { overflowY } as CSSStyleDeclaration;
    });
    const original = Range.prototype.getBoundingClientRect;
    Range.prototype.getBoundingClientRect = () => rect(200);
    scroller.getBoundingClientRect = () => rect(0);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "hello world", ranges: [[0, 5]],
    });
    expect(cleanup).not.toBeNull();
    expect(scroller.scrollTop).toBe(156);
    Range.prototype.getBoundingClientRect = original;
  });

  it("opens details, registers both highlights, and clears them after 1600ms", () => {
    vi.useFakeTimers();
    const page = docOf("<details><p>隐藏的正文</p></details>");
    const highlights = new Map<string, unknown>();
    const deleted: string[] = [];
    (window as Window & { Highlight: new (...ranges: Range[]) => unknown }).Highlight = class {
      ranges: Range[];
      constructor(...ranges: Range[]) { this.ranges = ranges; }
    };
    (window as Window & { CSS: { highlights: { set: (n: string, v: unknown) => void; delete: (n: string) => void } } }).CSS = {
      highlights: {
        set(name: string, value: unknown) { highlights.set(name, value); },
        delete(name: string) { deleted.push(name); highlights.delete(name); },
      },
    };
    const details = page.querySelector("details")!;
    expect(details.open).toBe(false);
    const cleanup = revealSearchLine(page, window, "a.html", {
      line: 0, text: "隐藏的正文", ranges: [[0, 2]],
    });
    expect(details.open).toBe(true);
    expect(highlights.has("mino-search-line")).toBe(true);
    expect(highlights.has("mino-search-hit")).toBe(true);
    const style = page.querySelector("style[data-mino-search-highlight]");
    expect(style?.textContent).toContain("mino-search-line");
    expect(style?.textContent).toContain("#4493f8) 15%");
    expect(style?.textContent).toContain("#4493f8) 35%");
    vi.advanceTimersByTime(1600);
    expect(highlights.has("mino-search-line")).toBe(false);
    expect(page.querySelector("style[data-mino-search-highlight]")).toBeNull();
    cleanup?.();
    expect(deleted).toContain("mino-search-line");
  });

  it("does not scroll when the line text does not match", () => {
    const page = docOf("<p>hello</p>");
    const scrolled = vi.spyOn(window, "scrollBy");
    expect(revealSearchLine(page, window, "a.html", { line: 0, text: "nope", ranges: [] })).toBeNull();
    expect(scrolled).not.toHaveBeenCalled();
  });
});
```

`<details><p>隐藏的正文</p></details>` 的可见行是 `隐藏的正文` 一行，因为 `p` 会在进入和离开时 flush，details 自己的空 flush 被丢掉。断言用这一行。

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/lib/search-locate.test.ts`

Expected: FAIL。`revealSearchLine` 未导出。

- [ ] **Step 3: Write minimal implementation**

在 `web/src/lib/search-locate.ts` 末尾加上：

```ts
export const SEARCH_SCROLL_MARGIN = 44;
export const SEARCH_HIGHLIGHT_MS = 1600;

const HIGHLIGHT_CSS = `::highlight(mino-search-line) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 15%, transparent);
}
::highlight(mino-search-hit) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 35%, transparent);
}`;

type HighlightWindow = Window & {
  Highlight?: new (...ranges: Range[]) => unknown;
  CSS?: { highlights?: { set(name: string, value: unknown): void; delete(name: string): void } };
};

function isScrollable(el: HTMLElement, win: Window): boolean {
  const overflowY = win.getComputedStyle(el).overflowY;
  if (overflowY !== "auto" && overflowY !== "scroll" && overflowY !== "overlay") return false;
  return el.scrollHeight > el.clientHeight;
}

function scrollRangeIntoView(range: Range, win: Window): void {
  const ancestors: HTMLElement[] = [];
  let node: Node | null = range.startContainer;
  while (node && node !== win.document) {
    if (node instanceof win.HTMLElement && isScrollable(node, win)) ancestors.push(node);
    node = node.parentNode;
  }
  for (const el of ancestors) {
    const next = range.getBoundingClientRect();
    el.scrollTop += next.top - el.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN;
  }
  win.scrollBy(0, range.getBoundingClientRect().top - SEARCH_SCROLL_MARGIN);
}

function openDetails(range: Range, win: Window): void {
  let node: Node | null = range.startContainer;
  while (node) {
    if (node instanceof win.HTMLDetailsElement) node.open = true;
    node = node.parentNode;
  }
}

function clearSearchHighlight(doc: Document, win: Window): void {
  const api = (win as HighlightWindow).CSS?.highlights;
  api?.delete("mino-search-line");
  api?.delete("mino-search-hit");
  doc.querySelector("style[data-mino-search-highlight]")?.remove();
}

function applySearchHighlight(doc: Document, win: Window, located: LocatedLine): void {
  const host = win as HighlightWindow;
  if (!host.Highlight || !host.CSS?.highlights) return;
  host.CSS.highlights.set("mino-search-line", new host.Highlight(located.line));
  host.CSS.highlights.set("mino-search-hit", new host.Highlight(...located.hits));
  if (doc.querySelector("style[data-mino-search-highlight]")) return;
  const style = doc.createElement("style");
  style.setAttribute("data-mino-search-highlight", "");
  style.textContent = HIGHLIGHT_CSS;
  (doc.head ?? doc.documentElement).appendChild(style);
}

export function revealSearchLine(
  doc: Document,
  win: Window,
  path: string,
  loc: LineLoc,
): (() => void) | null {
  const located = locateSearchLine(doc, path, loc);
  if (!located) return null;
  openDetails(located.line, win);
  scrollRangeIntoView(located.line, win);
  applySearchHighlight(doc, win, located);
  const timer = win.setTimeout(() => clearSearchHighlight(doc, win), SEARCH_HIGHLIGHT_MS);
  return () => {
    win.clearTimeout(timer);
    clearSearchHighlight(doc, win);
  };
}
```

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/lib/search-locate.test.ts`

Expected: PASS。若 jsdom 的 `details` 默认 `open` 为 true，断言会失败；那时先在测试里 `details.open = false`，再调用 `revealSearchLine`。

- [ ] **Step 5: Commit**

```bash
git add web/src/lib/search-locate.ts web/src/lib/search-locate.test.ts
git commit -m "$(cat <<'EOF'
feat(web): highlight a located search line briefly

EOF
)"
```

---

### Task 5: 片段点击交出 loc

**Files:**
- Modify: `web/src/features/search/SearchPane.tsx`
- Test: `web/src/features/search/SearchPane.test.tsx`

**Interfaces:**
- Consumes: `LineLoc` from `web/src/lib/fulltext.ts`。`Snippet.loc`。
- Produces: `SearchPaneProps.onOpenSnippet: (path: string, loc: LineLoc) => void`。片段 `loc` 非空时只调用它。`loc` 为空时只调用 `onOpenPath(path)`。文件行不调用 `onOpenSnippet`。

- [ ] **Step 1: Write the failing test**

在 `SearchPane.test.tsx` 里，每个已有的 `<SearchPane` 都加上 `onOpenSnippet={() => {}}`。`SearchHarness` 同样加上。`onOpenPath={onOpenPath}` 的那次渲染也加上 `onOpenSnippet={() => {}}`。

在 `describe("SearchPane")` 末尾加上：

```tsx
it("opens a snippet at its location", async () => {
  const onOpenSnippet = vi.fn();
  const onOpenPath = vi.fn();
  const loc = { line: 4, text: "全文搜索支持索引", ranges: [[0, 2]] as [number, number][] };
  vi.stubGlobal("fetch", async () => json({
    ...hit,
    results: [{
      path: "docs/sample.md",
      matches: 1,
      truncated: false,
      snippets: [{ text: "全文搜索支持索引", ranges: [[0, 2]], loc }],
    }],
  }));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  const snippet = await view.findByTitle("全文搜索支持索引");
  await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
  expect(onOpenSnippet).toHaveBeenCalledWith("docs/sample.md", loc);
  expect(onOpenPath).not.toHaveBeenCalled();
});

it("activates a snippet with Enter", async () => {
  const onOpenSnippet = vi.fn();
  const loc = { line: 4, text: "全文搜索支持索引", ranges: [[0, 2]] as [number, number][] };
  vi.stubGlobal("fetch", async () => json({
    ...hit,
    results: [{
      path: "docs/sample.md",
      matches: 1,
      truncated: false,
      snippets: [{ text: "全文搜索支持索引", ranges: [[0, 2]], loc }],
    }],
  }));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={() => {}} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  const snippet = await view.findByTitle("全文搜索支持索引");
  snippet.focus();
  await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).keyboard("{Enter}");
  expect(onOpenSnippet).toHaveBeenCalledWith("docs/sample.md", loc);
});

it("opens a snippet without a location through onOpenPath", async () => {
  const onOpenSnippet = vi.fn();
  const onOpenPath = vi.fn();
  vi.stubGlobal("fetch", async () => json(hit));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  const snippet = await view.findByTitle("全文搜索支持索引");
  await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(snippet);
  expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
  expect(onOpenSnippet).not.toHaveBeenCalled();
});

it("opens a file row without a locate request", async () => {
  const onOpenSnippet = vi.fn();
  const onOpenPath = vi.fn();
  vi.stubGlobal("fetch", async () => json(hit));
  const view = render(
    <SearchPane enabled onEnable={() => {}} onOpenPath={onOpenPath} onOpenSnippet={onOpenSnippet} focusToken={0} query="全文" onQueryChange={() => {}} />,
  );
  const file = await view.findByTitle("docs/sample.md");
  await userEvent.setup({ advanceTimers: vi.advanceTimersByTime }).click(file);
  expect(onOpenPath).not.toHaveBeenCalled();
  expect(onOpenSnippet).not.toHaveBeenCalled();
  fireEvent.keyDown(file, { key: "Enter" });
  expect(onOpenPath).toHaveBeenCalledWith("docs/sample.md");
  expect(onOpenSnippet).not.toHaveBeenCalled();
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: FAIL。`onOpenSnippet` 还不是 prop，或点击片段没有调用它。

- [ ] **Step 3: Write minimal implementation**

`SearchPaneProps` 增加 `onOpenSnippet: (path: string, loc: LineLoc) => void`，并从 `../../lib/fulltext` 引入 `LineLoc`。

`FileRow` 增加 `onOpenSnippet: (loc: LineLoc) => void`。片段按钮的 `onClick` 改为：

```tsx
onClick={() => {
  if (snippet.loc) onOpenSnippet(snippet.loc);
  else onOpen();
}}
```

`SearchPane` 渲染 `FileRow` 时：

```tsx
onOpen={() => onOpenPath(file.path)}
onOpenSnippet={(loc) => onOpenSnippet(file.path, loc)}
```

文件行的 `onClick={onToggle}` 和 `ul` 上文件行 Enter 调用 `onOpenPath` 的逻辑不动。

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/features/search/SearchPane.test.tsx`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/search/SearchPane.tsx web/src/features/search/SearchPane.test.tsx
git commit -m "$(cat <<'EOF'
feat(web): open a search snippet at its preview line

EOF
)"
```

---

### Task 6: 预览就绪后执行定位

**Files:**
- Modify: `web/src/features/preview/PreviewPane.tsx`
- Modify: `web/src/features/preview/PreviewPane.test.tsx`
- Modify: `web/src/app/WorkbenchApp.tsx`

**Interfaces:**
- Consumes: `revealSearchLine` 与 `SearchLocateRequest` from `web/src/lib/search-locate.ts`。`LineLoc`。现有 `displayedPath`：Markdown 在 `preview-ready` 时写入，HTML 在 iframe `load` 且 `loadedPreviewPath` 不是 Markdown 时写入。`handleOpenPath(path: string, force?: boolean)`。`fileIndex: string[]`。
- Produces: `PreviewPane` 新增可选属性 `locate?: SearchLocateRequest | null`。`displayedPath === locate.path` 之后对同一个 `nonce` 只调用一次 `revealSearchLine`。路径还没对齐时不调用。文本对不上也算这一次已经执行。新的 `nonce`、`locate` 变为 `null`、或卸载时调用上一次返回的清除函数。`WorkbenchApp` 的 `handleOpenSnippet` 在路径属于 `fileIndex` 时调用 `handleOpenPath` 并把 `nonce` 从 1 递增保存；不在索引里时只调用 `handleOpenPath`。

- [ ] **Step 1: Write the failing test**

在 `PreviewPane.test.tsx` 引入 `previewErrorMessage` 和 `previewReadyMessage`。加上辅助函数和四个测试：

```tsx
import { previewErrorMessage, previewReadyMessage } from "../../lib/preview-session";
import type { SearchLocateRequest } from "../../lib/search-locate";

function frameDocument(html: string): Document {
  return new DOMParser().parseFromString(html, "text/html");
}

function highlightsOf(win: Window) {
  return (win as Window & { CSS: { highlights: { map: Map<string, unknown> } } }).CSS.highlights.map;
}

const deletedHighlights: string[] = [];

function installPreview(node: HTMLIFrameElement, path: string, html: string) {
  const doc = frameDocument(html);
  const highlights = {
    map: new Map<string, unknown>(),
    set(name: string, value: unknown) { this.map.set(name, value); },
    delete(name: string) {
      deletedHighlights.push(name);
      this.map.delete(name);
    },
  };
  const win = {
    document: doc,
    HTMLElement: window.HTMLElement,
    HTMLDetailsElement: window.HTMLDetailsElement,
    getComputedStyle: window.getComputedStyle.bind(window),
    scrollBy() {},
    setTimeout: window.setTimeout.bind(window),
    clearTimeout: window.clearTimeout.bind(window),
    location: { origin: window.location.origin, pathname: `/apps/${path}` },
    Highlight: class { constructor(...ranges: Range[]) { this.ranges = ranges; } ranges: Range[] },
    CSS: { highlights },
    postMessage: vi.fn(),
  };
  Object.defineProperty(node, "contentDocument", { configurable: true, get: () => doc });
  Object.defineProperty(node, "contentWindow", { configurable: true, get: () => win });
  return win;
}

const helloLoc: SearchLocateRequest = {
  path: "hello.html",
  nonce: 1,
  loc: { line: 0, text: "hello", ranges: [[0, 5]] },
};
```

测试正文：

```tsx
it("locates an html file after load and does not change src for a later snippet", () => {
  const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
  let win: ReturnType<typeof installPreview> | null = null;
  const view = render(
    <PreviewPane
      openSignal={signal}
      previewWidth="wide"
      locate={helloLoc}
      onIframeRef={(node) => {
        if (node && !win) win = installPreview(node, "hello.html", "<p>hello</p>");
      }}
    />,
  );
  const iframe = view.container.querySelector("iframe");
  expect(highlightsOf(win!).size).toBe(0);
  const src = iframe?.getAttribute("src");
  iframe?.dispatchEvent(new Event("load"));
  expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
  deletedHighlights.length = 0;
  view.rerender(
    <PreviewPane
      openSignal={signal}
      previewWidth="wide"
      locate={{ ...helloLoc, nonce: 2, loc: { line: 0, text: "hello", ranges: [[0, 2]] } }}
      onIframeRef={(node) => {
        if (node && !win) win = installPreview(node, "hello.html", "<p>hello</p>");
      }}
    />,
  );
  expect(iframe?.getAttribute("src")).toBe(src);
  expect(deletedHighlights).toContain("mino-search-line");
  expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
});

it("waits for preview-ready before locating markdown", () => {
  const signal: PreviewOpenSignal = { path: "docs/a.md", force: false, nonce: 1 };
  let win: ReturnType<typeof installPreview> | null = null;
  const locate: SearchLocateRequest = {
    path: "docs/a.md",
    nonce: 1,
    loc: { line: 0, text: "正文", ranges: [] },
  };
  const view = render(
    <PreviewPane
      openSignal={signal}
      previewWidth="wide"
      locate={locate}
      onIframeRef={(node) => {
        if (node) {
          win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
        }
      }}
    />,
  );
  view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
  expect(highlightsOf(win!).size).toBe(0);
  window.dispatchEvent(new MessageEvent("message", {
    origin: window.location.origin,
    data: previewReadyMessage("docs/a.md"),
  }));
  expect(highlightsOf(win!).has("mino-search-line")).toBe(true);
});

it("does not highlight when the preview text differs", () => {
  const signal: PreviewOpenSignal = { path: "hello.html", force: false, nonce: 2 };
  let win: ReturnType<typeof installPreview> | null = null;
  const view = render(
    <PreviewPane
      openSignal={signal}
      previewWidth="wide"
      locate={{ ...helloLoc, loc: { line: 0, text: "nope", ranges: [] } }}
      onIframeRef={(node) => {
        if (node) win = installPreview(node, "hello.html", "<p>hello</p>");
      }}
    />,
  );
  view.container.querySelector("iframe")?.dispatchEvent(new Event("load"));
  expect(highlightsOf(win!).size).toBe(0);
});

it("does not locate after preview-error", () => {
  const signal: PreviewOpenSignal = { path: "docs/a.md", force: false, nonce: 1 };
  let win: ReturnType<typeof installPreview> | null = null;
  const view = render(
    <PreviewPane
      openSignal={signal}
      previewWidth="wide"
      locate={{
        path: "docs/a.md",
        nonce: 1,
        loc: { line: 0, text: "正文", ranges: [] },
      }}
      onIframeRef={(node) => {
        if (node) win = installPreview(node, "docs/a.md", '<main id="content"><p>正文</p></main>');
      }}
    />,
  );
  window.dispatchEvent(new MessageEvent("message", {
    origin: window.location.origin,
    data: previewErrorMessage("docs/a.md"),
  }));
  expect(highlightsOf(win!).size).toBe(0);
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npx vitest run src/features/preview/PreviewPane.test.tsx`

Expected: FAIL。`locate` 还不是 prop，加载后没有 Highlight。

- [ ] **Step 3: Write minimal implementation**

`PreviewPaneProps` 增加 `locate?: SearchLocateRequest | null`。组件内：

```tsx
const locateClearRef = useRef<(() => void) | null>(null);
const appliedLocateNonce = useRef(0);

useEffect(() => {
  return () => {
    locateClearRef.current?.();
    locateClearRef.current = null;
  };
}, []);

useEffect(() => {
  if (!locate) {
    locateClearRef.current?.();
    locateClearRef.current = null;
    return;
  }
  if (displayedPath !== locate.path) return;
  if (appliedLocateNonce.current === locate.nonce) return;
  appliedLocateNonce.current = locate.nonce;
  locateClearRef.current?.();
  locateClearRef.current = null;
  let doc: Document | null = null;
  let win: Window | null = null;
  try {
    doc = iframeRef.current?.contentDocument ?? null;
    win = iframeRef.current?.contentWindow ?? null;
  } catch {
    return;
  }
  if (!doc || !win) return;
  locateClearRef.current = revealSearchLine(doc, win, locate.path, locate.loc);
}, [locate, displayedPath]);
```

`locate` 从 props 解构。引入 `revealSearchLine` 和 `SearchLocateRequest`。

`WorkbenchApp` 增加：

```tsx
const locateNonce = useRef(0);
const [searchLocate, setSearchLocate] = useState<SearchLocateRequest | null>(null);

const handleOpenSnippet = useCallback((path: string, loc: LineLoc) => {
  if (!fileIndex.includes(path)) {
    handleOpenPath(path);
    return;
  }
  handleOpenPath(path);
  locateNonce.current += 1;
  setSearchLocate({ path, loc, nonce: locateNonce.current });
}, [fileIndex, handleOpenPath]);
```

`SearchPane` 增加 `onOpenSnippet={handleOpenSnippet}`。`PreviewPane` 增加 `locate={searchLocate}`。引入 `LineLoc` 和 `SearchLocateRequest`。

- [ ] **Step 4: Run test to verify it passes**

Run: `cd web && npx vitest run src/features/preview/PreviewPane.test.tsx src/app/WorkbenchApp.search.test.tsx`

Expected: PASS。

- [ ] **Step 5: Commit**

```bash
git add web/src/features/preview/PreviewPane.tsx web/src/features/preview/PreviewPane.test.tsx web/src/app/WorkbenchApp.tsx
git commit -m "$(cat <<'EOF'
feat(web): scroll the preview to a search snippet

EOF
)"
```

---

### Task 7: 文档与嵌入的前端

**Files:**
- Modify: `docs/search.md`
- Modify: `docs/superpowers/specs/2026-12-09-search-jump-highlight-design.md`
- Modify: `internal/ui/dist/`（`npm run build` 生成）

**Interfaces:**
- Consumes: 已实现的 `loc` 与点击行为。
- Produces: `docs/search.md` 描述跳转。规格状态为 Approved。`internal/ui/dist` 含新的前端包。

- [ ] **Step 1: Update the search doc**

把 `docs/search.md` 查询一节最后一句改成：

```markdown
点击文件行展开或收起，文件行上按 Enter 只打开该文件。点击上下文行，或在上下文行上按 Enter，打开该文件并滚到预览里的对应可见行，整行与命中词高亮约 1.6 秒。对不上时只打开文件。
```

接口示例的片段改成：

```json
"snippets": [{
  "text": "…全文搜索支持预先扫描建立索引…",
  "ranges": [[3, 7]],
  "loc": { "line": 12, "text": "全文搜索支持预先扫描建立索引", "ranges": [[2, 4]] }
}]
```

在 `ranges` 那条说明后面加上：

```markdown
- `loc.line`：这条可见正文在提取结果里的下标，从 0 开始。`loc.text` 是整行。`loc.ranges` 是命中词在整行上的 UTF-16 区间，包含片段窗口外面的命中。
```

把限制里的这一条：

```markdown
- 不给行号，也不滚动到预览里的对应位置：Markdown 的可见行与源文件行不对应。
```

换成：

```markdown
- 不提供源文件行号。预览正文与索引不一致，或公式、mermaid 已经改写 DOM 时，只打开文件，不高亮。
```

把规格文件开头的 `**Status:** Draft` 改成 `**Status:** Approved`。

- [ ] **Step 2: Check the doc and rebuild the UI**

Run:

```bash
rg -n "不给行号，也不滚动" docs/search.md
rg -n "loc.line" docs/search.md
cd web && npm test && npm run build
```

Expected: 第一句 `rg` 没有匹配。第二句有匹配。`npm test` 与 `npm run build` 都成功。

- [ ] **Step 3: Commit**

```bash
git add docs/search.md docs/superpowers/specs/2026-12-09-search-jump-highlight-design.md internal/ui/dist
git commit -m "$(cat <<'EOF'
docs: describe jumping from a search snippet to its preview line

EOF
)"
```

若 `npm run build` 还改了 `internal/ui/dist` 以外的生成文件，把那些路径一并加入同一次提交。
