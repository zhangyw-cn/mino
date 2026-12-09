# 全文搜索：跳到预览中的对应行并短暂高亮

**Date:** 2026-12-09
**Status:** Approved
**Scope:** 点击全文搜索的一条片段时，打开该文件，在预览里滚到这一次出现的可见正文行，整行浅底、命中词再加深，1.6 秒后撤掉颜色。Markdown 与 HTML 都做。文件行的展开、收起和打开方式不变。

这取代 `2026-12-05-mino-fulltext-search-design.md` 里「点结果滚动到预览里的对应位置」那条非目标。源文件行号仍然不做：Markdown 的可见行与 `.md` 源行不对应，定位用的是 `Extract` 切出来的可见正文行。

## Problem

片段现在只调用 `onOpenPath(path)`。预览打开后停在顶部。索引里已经有按可见正文顺序排好的行，查询结果却没有告诉前端这是第几行，预览里也无法把这一行标出来。

## Goals

1. 点片段行，或在片段按钮上按 Enter，打开该文件。文件已经在预览里时不重新加载。
2. 预览就绪后滚到这条片段对应的那一行，整行铺强调色 15% 的底，该行上的每个命中词再铺强调色 35% 的底。1.6 秒后撤掉颜色，滚动位置留下。
3. 同一句话出现两次时，两条片段分别落到两次出现。
4. 对不上时文件照常打开，不滚动，不加高亮，不弹错误。

## Non-Goals

- 源 Markdown 或 HTML 的文件行号、列号
- 点文件行也跳转。文件行点击仍只展开或收起；文件行上的 Enter 仍只打开文件并停在顶部
- 改片段窗口、省略号、侧栏 `ranges`、排序、条数上限、快捷键
- 改分片格式。行号只在查询时从内存里的行序算出来
- 新增 `postMessage` 类型，或往正文里插入 `<mark>`
- 等代码高亮、公式或 mermaid 完成后再定位
- 高亮一直留着，或对不上时高亮猜到的位置
- Quick Open、资源文件、未索引文件

## 行为

点片段且 `loc` 合法：打开文件，并记下一次定位请求。这个文件已经显示时，现有的 `decidePreviewAction` 返回 `skip`，页面不重新加载。预览就绪后滚到该行。该行顶部落在预览视口上沿往下 44px（两行 `--mino-height-row`）。落在折叠的 `details` 里时，先把各级祖先 `details` 打开，再滚动和高亮。遍历时折叠的 `details` 也要走完其子树，行号不因为它是关着的就跳过。

整行底色是 `color-mix(in srgb, var(--mino-accent, #4493f8) 15%, transparent)`。命中词是同一强调色的 35%，叠在行底上面。侧栏省略号外面、这一行上的命中词也算。1.6 秒从高亮加上去开始算。同一文件再点另一条片段时，上一处立刻去掉，滚到新行，1.6 秒重新计时。加载过程中连点时只认最后一次请求。

`loc` 不合法、行号超出、规范化后的正文与 `loc.text` 不同、文档跨源、或浏览器没有 `CSS.highlights` 时：文件照常打开。没有 `CSS.highlights` 时仍然滚动；其余失败情况不滚动，也不加高亮。

文件已经打开、公式或 mermaid 已经改写正文时，按当时的 DOM 走。对不上就停，预览留在原地。首次打开 Markdown 时，`preview-ready` 早于这些增强，源码还在，行号对得上。不等待增强。

## 查询结果

侧栏继续用 `text` 和 `ranges`。每条片段增加 `loc`。它在按命中次数排序、截到前 5 条之前就绑上。

```json
{
  "text": "…全文搜索支持预先扫描…",
  "ranges": [[1, 5]],
  "loc": {
    "line": 12,
    "text": "全文搜索支持预先扫描建立索引",
    "ranges": [[2, 4]]
  }
}
```

- `loc.line` 是该行在 `Extract` 结果里的下标，从 0 开始。JSON 不省略 0。
- `loc.text` 是这一整行合并空白之后的正文。
- `loc.ranges` 是命中词在 `loc.text` 上的 `[start, end)`，单位是 UTF-16 码元。收录这一行上的全部命中，包含片段窗口外面的那些。区间沿用 `matchLine` 合并后的跨度：拉丁前缀覆盖整词，重叠的中文双字合并成实际覆盖的字。

`loc.ranges` 用空数组，不用 JSON `null`。

Go 侧在 `Snippet` 上增加：

```go
type LineLoc struct {
    Line   int      `json:"line"`
    Text   string   `json:"text"`
    Ranges [][2]int `json:"ranges"`
}
```

`Line` 不加 `omitempty`。`Ranges` 至少是空切片。UTF-16 换算与 `buildSnippet` 的码元表相同：大于 U+FFFF 的码点占两个码元。换算作用在整行上，不按片段窗口裁切。

## 前端数据

`web/src/lib/fulltext.ts` 的 `Snippet` 增加 `loc: LineLoc | null`。

```ts
export type LineLoc = {
  line: number;
  text: string;
  ranges: [number, number][];
};
```

解析规则：

- `loc` 不是对象、`line` 不是大于等于 0 的整数、`text` 不是非空字符串时，片段保留，`loc` 为 `null`。
- `ranges` 里丢掉非二元组、端点不是有限数、`end <= start`、或 `end` 大于 `text.length` 的项。其余保留。滤完变成空数组时，`loc` 仍保留，定位时只铺整行。

`SearchPane` 增加 `onOpenSnippet(path: string, loc: LineLoc): void`。片段按钮的 click 是唯一入口；Enter 走按钮的默认激活，从而触发同一次 click。`loc` 非空时只调用 `onOpenSnippet`。`loc` 为空时只调用现有的 `onOpenPath(path)`。文件行上的 Enter 仍只调用 `onOpenPath(path)`。

`WorkbenchApp` 在路径属于当前文件索引时调用现有的打开逻辑，并保存 `{ path, loc, nonce }`。`nonce` 从 1 递增。路径不在索引里时不保存定位请求。这个对象交给 `PreviewPane` 的 `locate` 属性。

## 定位

定位在父页面执行，读预览 iframe 的 `contentDocument`。纯函数放在 `web/src/lib/search-locate.ts`，不依赖 React。

根节点：

- 路径是 Markdown：取 `#content`。只走它的子节点，容器本身不当成断行标签。目录和外壳不参与。`#content` 不存在则失败。
- 其他 HTML：从 `documentElement` 开始走。

标签表与 `internal/fulltext/extract.go` 相同。`details` 没有 `open` 时仍然走进去。

跳过整棵子树：`head`、`script`、`style`、`noscript`、`template`、`svg`、`iframe`。

断行：`br`、`p`、`div`、`li`、`tr`、`td`、`th`、`table`、`ul`、`ol`、`dl`、`dt`、`dd`、`pre`、`blockquote`、`h1`、`h2`、`h3`、`h4`、`h5`、`h6`、`section`、`article`、`header`、`footer`、`nav`、`aside`、`main`、`figure`、`figcaption`、`hr`、`address`、`caption`、`details`、`dialog`、`fieldset`、`hgroup`、`legend`、`menu`、`option`、`output`、`select`、`summary`、`textarea`。进入和离开时都先结束当前行。

`pre` 内的文本只按 `\n` 切开并在切口结束当前行，不把 `\r\n` 当成单独的规则。不换行空格先换成普通空格。然后用与 Go `unicode.IsSpace` 相同的空白（`\t`、`\n`、`\v`、`\f`、`\r`、空格、U+0085、U+00A0，以及 Unicode 分类 Zs、Zl、Zp）做 `strings.Fields`：丢掉首尾空白，内部连续空白收成一个 U+0020，空行丢掉。

客户端全程用 UTF-16 偏移，与 DOM 文本节点的偏移一致。走到 `loc.line` 后，规范化字符串必须与 `loc.text` 用 JavaScript `===` 相等。行数不够或不相等则返回失败。

对得上时，为规范化字符串的每个码元记下它来自哪个文本节点的哪个偏移。由一段空白收成的那一个空格，对应原始空白的整段；这段空白跨过多个文本节点时，Range 从第一段的起点到最后一段的终点。首尾被丢掉的空白不进入这一行。整行 Range 从第一个有贡献的码元到最后一个。`loc.ranges` 的每一段同样映射成 Range。

## 高亮与滚动

上色用 CSS Custom Highlight，不修改文本节点。`PreviewPane` 在定位成功后：

1. 把该行每个祖先 `details` 的 `open` 设为 true。
2. 注册 Highlight。整行 Range 放进 `mino-search-line`，命中 Range 放进 `mino-search-hit`。
3. 向 iframe 插入一个 `<style data-mino-search-highlight>`。有 `head` 时放进 `head`，否则放在 `documentElement` 下。内容是：

```css
::highlight(mino-search-line) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 15%, transparent);
}
::highlight(mino-search-hit) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 35%, transparent);
}
```

4. 从最内层可滚动祖先开始，逐层把该行滚进视野，最后滚动 iframe 的 window。每一层重新读取 Range 的位置。可滚动指纵向 overflow 为 `auto`、`scroll` 或 `overlay`，且 `scrollHeight > clientHeight`。该行顶部对齐到这一层可视区域上沿往下 44px。行比可视区域更高时仍对齐顶部。
5. 1600ms 后删除这两个名字的 Highlight 和那个 style。新的一次定位或组件卸载会立刻做同一件事，并取消尚未触发的计时。同一次 `nonce` 在显示路径对齐后只执行一次：文本对不上也算执行完，计时结束或被清掉之后不重新铺色。显示路径还没对齐时的等待不算执行，也不会重置后来的 1600ms。

没有 `Highlight` 或 `CSS.highlights` 时跳过第 2 步和第 3 步，仍然打开 `details` 并滚动。

执行条件：`locate.path` 等于预览当前显示的路径。这个显示路径是现有的 `displayedPath`（Markdown 来自 `preview-ready`，HTML 来自 iframe 的 `load`）。不用 iframe 的地址栏判断，因为 Markdown 原地换文档时地址栏仍是上一个 `/apps/` 路径。显示路径还不是目标时等待，不在旧文档上铺色。`preview-error` 不会把显示路径改成目标，因此不会铺色。读取 `contentDocument` 抛错时视为失败。

定位不另外调用 `applyOpen`，也不把打开强制成重新加载。

## 文档

`docs/search.md`：

- 查询一节写明：点上下文行打开文件，并滚到预览里的对应可见行，整行与命中词短暂高亮约 1.6 秒。点文件行或在文件行上按 Enter 不定位。
- 接口示例里的片段加上 `loc`。
- 删掉限制里「不给行号，也不滚动到预览里的对应位置」这一条。改成：不提供源文件行号；预览正文与索引不一致，或公式、mermaid 已经改写 DOM 时，只打开文件，不高亮。

## Testing

`internal/fulltext/index_test.go`：

- 两行都是 `same` 时，两条片段的 `loc.line` 是 0 和 1。十行命中次数相同且只留前 5 条时，`line` 是 0 到 4，`matches` 仍是 10。
- 后面一行命中更多、排序后排到第一条时，它的 `loc.line` 仍是原文下标。用 `["needle", "needle needle"]` 查询 `needle`，第一条片段的 `line` 是 1。
- `needle` 加 600 个 `-` 再加 `needle`：`text` 与 `ranges` 仍只包住第一处附近的窗口；`loc.text` 是整行；`loc.ranges` 有两处，第二处起点比第一处晚 606 个 UTF-16 码元。
- `😀全文搜索` 查询 `搜索` 时，`loc.ranges` 是 `[4, 6]`。
- `preview width` 查询 `previ` 时，`loc.ranges` 覆盖 `preview`。`数据库连接池` 查询 `库` 时，`loc.ranges` 是 `[[2, 3]]`。
- 序列化后的 JSON 含有 `"line":0`。

`web/src/lib/fulltext.test.ts`：合法 `loc` 被保留。`loc` 缺失、`line` 为负数或小数、`text` 为空或不是字符串时，片段还在，`loc` 为 `null`。`ranges` 里越界或颠倒的区间被丢掉，合法区间留下；全部丢掉时 `loc` 仍在，`ranges` 为空数组。

`web/src/lib/search-locate.test.ts` 用 `DOMParser` 覆盖与 `extract_test.go` 相同的预期行：跳过 script 与 style、块级断行、pre 按换行分行、空白合并、实体已由解析器解码后的正文、畸形标签仍能取出正文、跳过 template 与 iframe、不换行空格、details 与 summary、表格 caption 与 select。另外：

- 行号超出或文本不同时返回失败。
- 对得上时，整行 Range 的字符串是 `loc.text`，命中 Range 的字符串是对应命中词。
- `<p>hello   world</p>` 的规范化行是 `hello world`，中间那个空格的 Range 覆盖原始的三个空格。
- `#content` 之外的字不计入；`#content` 缺失时失败。
- 没有 `CSS.highlights` 的桩上，滚动函数仍按 44px 调整 `scrollTop`：Range 顶部距祖先可视顶 200px 时，`scrollTop` 增加 156。有 Highlight 桩时注册两个名字，1600ms 后删除。祖先 `details` 变为打开。

`SearchPane.test.tsx`：点击片段和片段上的 Enter 调用 `onOpenSnippet(path, loc)`。`loc` 为空时调用 `onOpenPath`。点击文件行仍只展开或收起。文件行上的 Enter 只调用 `onOpenPath`。

`PreviewPane.test.tsx`：文件已经显示时立刻定位，iframe 的 `src` 不变。Markdown 在 `preview-ready` 且路径一致后才定位；就绪前不对旧文档铺色。HTML 在 iframe `load` 之后定位。后一次 `nonce` 清掉前一次的 Highlight。文本对不上时不注册 Highlight。`preview-error` 不定位。

`cd web && npm test` 与相关 Go 测试 `go test ./internal/fulltext/` 覆盖上述用例。

## 单元

| 单元 | 做什么 | 依赖 |
|---|---|---|
| `internal/fulltext/index.go` | 给片段填 `loc` | 现有 `matchLine`、`buildSnippet` |
| `web/src/lib/fulltext.ts` | 解析 `loc` | 无 |
| `web/src/lib/search-locate.ts` | 按 `Extract` 的规则走 DOM，映射 Range，滚动，铺色与清除 | DOM |
| `web/src/features/search/SearchPane.tsx` | 片段激活时交出 `loc` | `LineLoc` |
| `web/src/app/WorkbenchApp.tsx` | 打开文件并保存最新定位请求 | 上面两个 |
| `web/src/features/preview/PreviewPane.tsx` | 显示路径一致时执行定位 | `search-locate` |
| `docs/search.md` | 写上跳转、`loc` 和失败时的行为 | 无 |
