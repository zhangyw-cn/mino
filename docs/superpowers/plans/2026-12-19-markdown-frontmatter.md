# Markdown front matter 预览 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 文件开头的 YAML front matter 在 Markdown 预览里显示成正文上方的元数据卡片，字段按文件顺序展示，数组显示成胶囊；空块隐藏，坏块回退到普通 Markdown。

**Architecture:** 在 `internal/prerender` 里、goldmark 转换与公式预处理之前切出并解析 `---` 块，把元数据渲染成受清洗的 HTML 片段放在正文前面。样式只加在 `web/src/md/viewer.css`；前端仍画服务端 HTML、抽 `h1`–`h3` 大纲，不需要改逻辑。全文索引读可见文本，元数据自然被索引。

**Tech Stack:** Go 1.24.4、goldmark 1.7.8、bluemonday 1.0.27、`gopkg.in/yaml.v3` v3.0.1、TypeScript、React 19、Vitest（node 环境读 CSS）。

**Spec:** `docs/superpowers/specs/2026-12-19-markdown-frontmatter-design.md`

## Global Constraints

- 只支持文件开头的 YAML front matter（`---` 行包起来）。不做 TOML（`+++`）、JSON front matter，不做编辑、折叠、标签链接。
- 只在服务端渲染。前端不解析 YAML，不改 `MarkdownViewer` 逻辑、`/api/*`、`/api/raw/`、HTML 预览。
- 渲染器 id 最终为 `markdown-gfm-v4`。新增依赖只有 `gopkg.in/yaml.v3` v3.0.1。
- 空块（含只有注释的块）去掉，不生成卡片；YAML 报错、顶层不是映射、没有闭合行：整篇源文件按原样走普通 Markdown。
- 字段按文件顺序、键名照原样。标量显示文本；纯标量数组的每项显示成 `<span class="frontmatter-tag">` 胶囊；映射、含非标量项的数组、多行标量用 `<pre class="frontmatter-nested">` 显示 YAML 文本。空值仍保留字段行，值为空。
- 卡片 HTML 不产生 `h1`–`h6`、不参与 `PreprocessMath`。值是文本，全部经 `escapeHTML` 转义，再走现有 bluemonday 清洗。
- 卡片标记：`div.frontmatter` > `dl.frontmatter-fields` > `div.frontmatter-field` > `dt.frontmatter-key` + `dd.frontmatter-value`；胶囊是 `span.frontmatter-tag`，嵌套是 `pre.frontmatter-nested`。相邻胶囊之间用一个空格分隔。
- 可见元数据被全文搜索索引；不改 `internal/fulltext`。大纲只取 `h1`–`h3`。
- `viewer.css` 只用语义 token，不写颜色字面量（`web/src/styles/no-raw-color.test.ts` 会拦）。界面文案用简体中文，README 用英文。

## Review Focus

- Windows 文件开头带 BOM、行尾 `\r\n`：仍显示卡片，键和值里不能残留 `\r`。
- YAML 块标量里出现缩进的 `---` 行：不能提前当成闭合行。
- 文件只有 front matter、没有正文：卡片照样显示，不报错、不留下分隔线。
- null、数字、布尔标量：都列出来，按文本显示，不崩溃；null 的值为空。
- 键名和值里有 HTML 特殊字符（`<script>`、`<b>`、`onerror=`）：只能成为转义文本，不能成为标记。

每条都在 Task 1 的测试里钉住。

## File Structure

- Create `internal/prerender/frontmatter.go` — 检出 YAML 块、解析 `yaml.Node`、渲染卡片 HTML。
- Modify `internal/prerender/markdown.go` — 先切块再预处理公式；卡片拼在正文前一起清洗；升渲染器 id。
- Create `internal/prerender/frontmatter_test.go` — 卡片的全部行为测试。
- Modify `internal/prerender/markdown_test.go`、`internal/prerender/service_test.go` — 更新当前渲染器 id 的断言。
- Modify `go.mod`、`go.sum` — 加 `gopkg.in/yaml.v3`。
- Modify `web/src/md/viewer.css` — 卡片样式。
- Create `web/src/md/frontmatter-style.test.ts` — 卡片样式用 token 的断言。
- Modify `web/src/md/MarkdownViewer.test.tsx` — 卡片显示、但不进大纲。
- Modify `README.md` — Markdown preview 一节记录 front matter。

---

### Task 1: 服务端把 front matter 渲染成卡片

**Files:**
- Create: `internal/prerender/frontmatter.go`
- Modify: `internal/prerender/markdown.go`
- Create: `internal/prerender/frontmatter_test.go`
- Modify: `go.mod`, `go.sum`

**Interfaces:**
- Consumes: 现有的 `escapeHTML(string) string`（`math.go`）。
- Produces: `MarkdownRenderer.Render` 在卡片存在时返回卡片 HTML + 正文 HTML；标记类名见 Global Constraints。新增内部函数 `splitFrontMatter(src string) (root *yaml.Node, body string, ok bool)` 与 `renderFrontMatter(root *yaml.Node) string`，Task 2 不改它们的签名。

- [ ] **Step 1: Write the failing tests**

新建 `internal/prerender/frontmatter_test.go`：

```go
package prerender_test

import (
	"strings"
	"testing"

	"github.com/zhangyw-cn/mino/internal/prerender"
)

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

func TestMarkdownRendererFrontMatterEmpty(t *testing.T) {
	r := prerender.NewMarkdownRenderer()
	html, err := r.Render([]byte("---\n---\n# Hi\n"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "frontmatter") || strings.Contains(html, "<hr") || strings.Contains(html, "<h2") {
		t.Fatalf("empty front matter left output: %s", html)
	}
	if !strings.Contains(html, "<h1") {
		t.Fatalf("body lost: %s", html)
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
		html, err := r.Render([]byte("---\ncount: 2\nready: true\nempty:\n---\nBody\n"))
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			`<dt class="frontmatter-key">count</dt><dd class="frontmatter-value">2</dd>`,
			`<dt class="frontmatter-key">ready</dt><dd class="frontmatter-value">true</dd>`,
			`<dt class="frontmatter-key">empty</dt><dd class="frontmatter-value"></dd>`,
		} {
			if !strings.Contains(html, want) {
				t.Fatalf("missing %q in %s", want, html)
			}
		}
	})
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/prerender -run 'TestMarkdownRendererFrontMatter' -v`
Expected: FAIL；卡片相关断言失败，现有渲染器把 YAML 交给 goldmark。

- [ ] **Step 3: Implement parsing and rendering**

Run: `go get gopkg.in/yaml.v3@v3.0.1`，然后新建 `internal/prerender/frontmatter.go`，包含：

```go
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
func splitFrontMatter(src string) (root *yaml.Node, body string, ok bool)

// renderFrontMatter 把映射节点渲染为卡片 HTML；没有字段时返回空字符串。
func renderFrontMatter(root *yaml.Node) string
```

实现规则：

- 打开行和闭合行都是**行首没有空白**、去掉行尾空格、tab、`\r` 后等于 `---` 的行。打开行允许在 UTF-8 BOM 之后。闭合行必须出现在打开行之后；它后面第一个换行之后是 `body`。找不到闭合行返回 `ok=false`。
- 用 `yaml.Unmarshal` 读进 `yaml.Node`。没有内容、只有注释、顶层 `!!null` 视为空块（`root=nil`、`ok=true`）；报错或顶层不是 `MappingNode` 返回 `ok=false`。
- `frontMatterField` 的 `key` 取键节点文本；非标量键用 `strings.TrimSpace(string(yaml.Marshal(node)))`。值：`SequenceNode` 且所有子节点都是 `ScalarNode` → `chips=true`、`values` 为各项 `Value`（空项是空字符串）；`MappingNode`、含非标量项的 `SequenceNode`、或含换行的标量 → `nested=true`、`text=strings.TrimSpace(string(yaml.Marshal(value)))`；其余标量 → `text=value.Value`（null 也是空字符串）。
- `renderFrontMatter` 的每个字段输出 `<div class="frontmatter-field"><dt class="frontmatter-key">KEY</dt><dd class="frontmatter-value">VALUE</dd></div>`；`chips` 时 VALUE 是以单个空格分隔的 `<span class="frontmatter-tag">…</span>`，`nested` 时是 `<pre class="frontmatter-nested">…</pre>`，其余是转义文本。外层是 `<div class="frontmatter"><dl class="frontmatter-fields">…</dl></div>`。所有文本（含键）经 `escapeHTML`。没有字段返回 `""`。

修改 `internal/prerender/markdown.go` 的 `Render`：

```go
	source := string(src)
	root, body, ok := splitFrontMatter(source)
	card := ""
	if !ok {
		body = source
	} else if root != nil {
		card = renderFrontMatter(root)
	}
	pre := PreprocessMath(body)
	var buf bytes.Buffer
	if err := m.md.Convert([]byte(pre), &buf); err != nil {
		return "", err
	}
	return m.policy.Sanitize(card + buf.String()), nil
```

这一步不改 `ID()`，不添加清洗规则（bluemonday UGC 已经允许 `div`/`dl`/`dt`/`dd`/`span`/`pre`，`class` 已全局允许）。

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/prerender -run 'TestMarkdownRendererFrontMatter' -v`
Expected: PASS
Run: `go test ./internal/prerender ./internal/fulltext`
Expected: PASS（现有测试仍通过）

- [ ] **Step 5: Commit**

```bash
git add go.mod go.sum internal/prerender/frontmatter.go internal/prerender/markdown.go internal/prerender/frontmatter_test.go
git commit -m "feat(prerender): render markdown front matter as metadata"
```

---

### Task 2: 升渲染器 id，让旧缓存和索引失效

**Files:**
- Modify: `internal/prerender/markdown.go`
- Test: `internal/prerender/markdown_test.go`, `internal/prerender/service_test.go`

**Interfaces:**
- Consumes: Task 1 的 `MarkdownRenderer.Render`。
- Produces: `MarkdownRenderer.ID()` 返回 `"markdown-gfm-v4"`。`cache_test.go` 与 `fulltext/shard_test.go` 里的 `markdown-gfm-v3` 是任意旧 id，不改。

- [ ] **Step 1: Update the expected renderer id in tests**

- `markdown_test.go` 的 `TestMarkdownRendererGFMAndCode`：`r.ID() != "markdown-gfm-v4"`。
- `service_test.go` 的 `TestServiceHTMLRerendersOnRendererMismatch`：`meta.Renderer != "markdown-gfm-v4"`。
- `service_test.go` 的 `TestServiceHTMLServesFreshCache`：`cache.Store("docs/sample.md", "markdown-gfm-v4", info, src, "<p>from-cache</p>")`。
- `service_test.go` 的 `TestRendererID`：期望 `"markdown-gfm-v4"`。

- [ ] **Step 2: Run tests to verify they fail**

Run: `go test ./internal/prerender -run 'TestMarkdownRendererGFMAndCode|TestServiceHTMLRerendersOnRendererMismatch|TestServiceHTMLServesFreshCache|TestRendererID' -v`
Expected: FAIL，实际仍是 `markdown-gfm-v3`。

- [ ] **Step 3: Bump the renderer id**

`internal/prerender/markdown.go`：

```go
func (m *MarkdownRenderer) ID() string { return "markdown-gfm-v4" }
```

- [ ] **Step 4: Run tests to verify they pass**

Run: `go test ./internal/prerender ./internal/fulltext`
Expected: PASS；`TestServiceRebuildsWhenRendererChanges` 等现有重建测试也通过。

- [ ] **Step 5: Commit**

```bash
git add internal/prerender/markdown.go internal/prerender/markdown_test.go internal/prerender/service_test.go
git commit -m "chore(prerender): bump markdown renderer to v4"
```

---

### Task 3: 卡片样式、预览行为测试与文档

**Files:**
- Modify: `web/src/md/viewer.css`
- Create: `web/src/md/frontmatter-style.test.ts`
- Modify: `web/src/md/MarkdownViewer.test.tsx`
- Modify: `README.md`

**Interfaces:**
- Consumes: Task 1 的卡片 HTML 类名。
- Produces: 仅 CSS 与文档，无导出接口。

- [ ] **Step 1: Write the failing style test**

新建 `web/src/md/frontmatter-style.test.ts`：

```ts
// @vitest-environment node
import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const css = readFileSync(new URL("./viewer.css", import.meta.url), "utf8");

function rule(selector: string): string {
  const start = css.indexOf(selector);
  if (start < 0) throw new Error(`missing ${selector}`);
  const open = css.indexOf("{", start);
  const close = css.indexOf("}", open);
  return css.slice(open + 1, close);
}

describe("front matter card styles", () => {
  it("uses semantic tokens", () => {
    expect(rule(".markdown-body .frontmatter {")).toContain("background: var(--mino-bg-subtle)");
    expect(rule(".markdown-body .frontmatter {")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
    expect(rule(".markdown-body .frontmatter-key {")).toContain("color: var(--mino-fg-muted)");
    expect(rule(".markdown-body .frontmatter-key {")).toContain(
      "font-size: var(--mino-text-ui)",
    );
    expect(rule(".markdown-body .frontmatter-value {")).toContain(
      "font-size: var(--mino-text-prose)",
    );
    expect(rule(".markdown-body .frontmatter-tag {")).toContain(
      "border: 1px solid var(--mino-border-muted)",
    );
  });
});
```

- [ ] **Step 2: Run test to verify it fails**

Run: `cd web && npm test -- src/md/frontmatter-style.test.ts`
Expected: FAIL，“missing .markdown-body .frontmatter {”。

- [ ] **Step 3: Add the card styles**

在 `web/src/md/viewer.css` 的 Markdown 正文规则附近加入：

```css
.markdown-body .frontmatter {
  margin: 0 0 var(--mino-space-5);
  padding: var(--mino-space-3) var(--mino-space-4);
  border: 1px solid var(--mino-border-muted);
  border-radius: var(--mino-radius-control);
  background: var(--mino-bg-subtle);
}
.markdown-body .frontmatter-fields {
  display: grid;
  gap: var(--mino-space-1);
  margin: 0;
}
.markdown-body .frontmatter-field {
  display: grid;
  grid-template-columns: minmax(4rem, max-content) minmax(0, 1fr);
  align-items: baseline;
  gap: var(--mino-space-3);
}
.markdown-body .frontmatter-key {
  color: var(--mino-fg-muted);
  font-size: var(--mino-text-ui);
}
.markdown-body .frontmatter-value {
  margin: 0;
  min-width: 0;
  color: var(--mino-fg);
  font-size: var(--mino-text-prose);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
.markdown-body .frontmatter-tag {
  display: inline-block;
  margin: 0 var(--mino-space-1) var(--mino-space-1) 0;
  padding: 0 var(--mino-space-2);
  border: 1px solid var(--mino-border-muted);
  border-radius: var(--mino-radius-control);
  background: var(--mino-bg-canvas);
  color: var(--mino-fg);
  font-size: var(--mino-text-ui);
}
.markdown-body .frontmatter-nested {
  margin: 0;
  padding: 0;
  border: 0;
  background: transparent;
  font-size: var(--mino-text-ui);
  white-space: pre-wrap;
}
```

- [ ] **Step 4: Run style test to verify it passes**

Run: `cd web && npm test -- src/md/frontmatter-style.test.ts`
Expected: PASS

- [ ] **Step 5: Add the viewer outline test**

在 `web/src/md/MarkdownViewer.test.tsx` 的 `"assigns heading ids and wires TOC nav links after paint"` 测试后加：

```tsx
it("keeps front matter out of the outline", async () => {
  const html = [
    '<div class="frontmatter"><dl class="frontmatter-fields">',
    '<div class="frontmatter-field"><dt class="frontmatter-key">title</dt><dd class="frontmatter-value">我的笔记</dd></div>',
    '<div class="frontmatter-field"><dt class="frontmatter-key">tags</dt><dd class="frontmatter-value"><span class="frontmatter-tag">sre</span></dd></div>',
    "</dl></div>",
    "<h1>Body Title</h1>",
  ].join("");
  vi.stubGlobal(
    "fetch",
    vi.fn().mockResolvedValue(
      new Response(html, { status: 200, headers: { "Content-Type": "text/html" } }),
    ),
  );
  const view = render(<MarkdownViewer initialPath="docs/frontmatter.md" />);
  await waitFor(() => {
    const content = view.container.querySelector("#content");
    expect(content?.querySelector(".frontmatter")?.textContent).toContain("我的笔记");
    expect(content?.querySelector(".frontmatter-tag")?.textContent).toBe("sre");
    expect(content?.querySelectorAll("h1, h2, h3").length).toBe(1);
    const links = Array.from(view.container.querySelectorAll("#toc-nav a.toc-link"));
    expect(links.map((a) => a.textContent?.trim())).toEqual(["Body Title"]);
  });
});
```

- [ ] **Step 6: Run the web tests**

Run: `cd web && npm test -- src/md/MarkdownViewer.test.tsx src/md/frontmatter-style.test.ts`
Expected: PASS

- [ ] **Step 7: Document the behavior**

在 `README.md` 的 `## Markdown preview` 开头说明段之后、`- **Outline**` 之前加：

```markdown
- **Front matter**: a leading YAML block between `---` lines renders as a metadata card above the body. Fields keep their file order and key names, and a sequence (such as `tags`) renders as chips. A `title` stays a field, not a page heading. The card adds no outline entries; its visible text is indexed by full-text search. An empty block is hidden, and malformed YAML, an unclosed block, or a non-mapping block falls back to normal Markdown.
```

- [ ] **Step 8: Run the full verification**

Run: `go test ./...`
Expected: PASS
Run: `cd web && npm test`
Expected: PASS

- [ ] **Step 9: Commit**

```bash
git add web/src/md/viewer.css web/src/md/frontmatter-style.test.ts web/src/md/MarkdownViewer.test.tsx README.md
git commit -m "feat(web): style markdown front matter card"
```
