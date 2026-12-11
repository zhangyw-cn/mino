# 全文搜索：跳转后视口粘住目标行

**Date:** 2026-12-11
**Status:** Approved
**Scope:** 点击全文搜索的一条片段后，目标行的顶停在预览视口上沿往下 44px。Markdown 在这次增强把上面的内容变高时，视口粘住这一行，不二次跳动，也不等增强结束才显示。HTML 换页时，第一次滚动写完才露出页面。行号被公式或 mermaid 改写对不上时，仍高亮这一行，或给出现有提示条。Markdown 与 HTML 都做。

这只补 `2026-12-09-search-jump-highlight-design.md` 和 `2026-12-10-search-highlight-contrast-design.md` 里「预览何时露出、滚动是否跟着变高、改写后的 DOM 如何对行」。高亮颜色、提示文案、1.6 秒、44px、`loc`、打开文件和 `details` 沿用那两份设计。

## Problem

HTML 换页会整页重载 iframe。`onLoad` 摘掉 `preview-pending` 时文档还在默认滚动位置，定位要等这次绘制之后的 effect。用户先看见左上角，下一帧才滚到目标行。

Markdown 换文件走 `paintFast`：先滚到顶部，发出 `preview-ready`，定位立刻滚到目标行；公式、代码高亮和 mermaid 在这之后才变高。定位时上面的图还是源码高度，变高后滚动位置不跟着改。片段在文件内按该行命中次数从多到少排，次数相同才保持文中顺序，所以列表第一条常常在页面上更靠下。先点另一个文件的第一条，再点这个文件的第一条时，视口会停在更靠上的那一条上。`example/docs/sample.md` 里 “A broken diagram … other diagrams …” 排在 “Each diagram has …” 前面，又在 mermaid 图下面，就是这个走位。

这句正文在坏掉的 mermaid 图后面。第一次打开时，高亮打在图还没变高的位置上，图一展开这行被顶出视口，1.6 秒后高亮撤掉，提示条也不会出现。文件已经打开、图已经换成 `figure.mermaid-block` 时，行号仍按源码行数计算，对不上这句，`locateSearchLine` 返回空。现有约定是只打开文件，不滚动、不高亮、也不出提示。

## Goals

1. 定位成功且这行要高亮时，行顶放在视口上沿往下 44px。上面的公式、代码高亮、视口附近的 mermaid 变高时，视口粘住这一行，补差是瞬间的。Markdown 马上显示，不等增强结束。
2. HTML 换页且这次带了定位时，滚动写完的下一帧才露出页面。这次要写的 `scrollLeft` 也在露出之前写完。
3. 严格定位返回空、但画上 `#content` 的那份 HTML 仍能对上 `loc` 时：正文行高亮并粘住；这行已经变成图或公式时，用现有提示条。
4. 源 HTML 对不上 `loc.text`、路径不一致、或没有这份 HTML 时，保持现在的结果：只打开文件，不滚动，不高亮，不出提示。

## Non-Goals

- 改 Go、`loc` 的形状、查询接口、片段排序
- 新增 `postMessage`，或往正文里插入 `<mark>`
- 改高亮颜色、提示文案「此行在页面上不可见」、1.6 秒、44px
- 等公式或 mermaid 完成才显示预览
- 平滑滚动，或在粘住回调里改水平位置
- 使用浏览器的 scroll anchoring
- 打开 mermaid 的 Code 模式，或在每次变高时重新分类
- 源文件行号、Quick Open、资源文件、未索引文件

## 边界

`revealSearchLine` 仍是预览唯一的定位入口。它定位、滚动、高亮或提示。高亮成功时记下这一行的 Range，并监听内容高度。下一次定位时调用的清理函数负责卸下监听。1.6 秒的计时器不卸这个监听。

`PreviewPane` 只管 HTML 的 `preview-pending` 何时摘掉。Markdown 原地换内容，不藏预览。

`MarkdownViewer` 在 `paintFast` 和 `paintReload` 把消毒 HTML 画上 `#content` 时，把增强之前的那一串写到预览窗口的 `previewSource`。形状是 `{ path: string, html: string }`。换一篇就覆盖。HTML 页没有这个字段。

## 第一次滚动和粘住

定位成功并且这行要高亮时，先按现有规则滚一次：可滚动祖先和窗口，行顶放在上沿往下 44px。然后监听 Markdown 的 `#content`，HTML 则监听 `documentElement`。

挂上监听后先看停止条件。已经满足就卸下。还没满足时，每次内容变高，Range 还在文档里，就用同一条规则补垂直滚动。差值是 0 就不写。补差是瞬间的。这些回调不改 `scrollLeft`。

停止条件看目标行之前、文档顺序更早的节点，下面每一项都要成立：

- 每一个公式元素内部已经有 `.katex`，或该元素带 `render-error`
- 每一个普通代码块带 `hljs` 或 `render-error`。普通代码块是 `pre code`，排除 `code.language-mermaid` 和 `pre.mermaid-source`
- 不再有 `pre code.language-mermaid`。只检查落在视口四边各向外 400px 范围内的那些。这 400px 与 mermaid 视口监听的 `rootMargin: "400px"` 相同

更远、这一轮不会渲染的 mermaid 不等。最后一次变高先补滚动，再卸监听。下一次定位或页面被换掉时也卸。Range 断开时卸下监听，呈现按「清理和出错」处理。

高亮从第一次把这行放进视口开始算 1.6 秒。后面的补差不重新计时。提示条不粘住。

## HTML 何时露出

HTML 换页时，`revealPreviewIfCurrent` 仍记下已显示路径和就绪代数。这次定位的路径就是该页、且这次 nonce 还没应用时，`preview-pending` 留着。其余情况在这里摘掉。

定位 effect 在路径和就绪代数都已对上、并开始处理这次 nonce 之后摘掉 `preview-pending`。文档拿不到、`revealSearchLine` 返回空、或抛错，也摘掉，不重试这次定位。路径或代数还没对上时不动它。`locate` 为空时也摘掉。

摘掉发生在滚动写入之后，下一帧看见的是目标行。同一份 HTML 再点另一条时页面已经可见，不重新加上 `preview-pending`，直接滚到那一行。

## 水平滚动

这次调用里要改的 `scrollLeft`，在摘掉 `preview-pending` 之前写完。需要还原时在同一次调用里还原完。

1.6 秒撤掉临时 overflow 时，若这一轴的 `scrollLeft` 会被夹回去、整页因此横跳，这段 overflow 和对应的 `scrollLeft` 留着。下一次定位、预览文档被换掉、或预览卸载时再还原。

## 行号换算

只在严格定位返回空之后做。读 `previewSource`。路径必须和这次定位的路径相同。源 HTML 是 `#content` 的内部片段，走这些顶层节点，不找 `#content`。走查规则与索引相同。

`loc.line` 上的文字必须等于 `loc.text`。不相等、没有 `previewSource`、路径不一致、或读取抛错：只打开文件，不滚动，不高亮，不出提示。

源行对上之后：

**普通正文，且行内没有公式。** 数它是第几个留下来的行。留下来的行跳过整段 mermaid 源码块和公式元素，其余换行规则不变。当前页面同样跳过 `figure.mermaid-block` 和公式元素，取同一个序号。代码高亮拆进内层节点，不跳过。这一行文字仍等于 `loc.text` 就高亮并粘住，命中区间仍用 `loc.ranges`。序号超出，或文字不等于 `loc.text`：只打开文件。

同一句话出现多次时，用这个序号区分。源 HTML 里的第二次出现，落到当前页面留下来的第二行，不取第一次文字相同的行。

**落在 mermaid 源码块或公式元素里。** 源 HTML 里这行属于第 n 个这样的块，并且是该块内的第 k 行。n 和 k 都从 0 开始，k 按同一套换行规则在块内计数。当前页面按文档顺序取第 n 个对应块：还没换掉的 `pre code.language-mermaid` 和 `figure.mermaid-block` 算同一条序列，公式元素单独一条序列。`pre` 里的原文还在时，取第 k 行；文字等于 `loc.text` 就高亮并粘住，否则只打开文件。`figure.mermaid-block` 算已经换成图，里面的 `pre.mermaid-source` 不算原文还在，不按第 k 行去高亮。公式元素里已经有 `.katex` 或带 `render-error` 时也算已经换成。这两种都出现现有提示条，并把这个块滚进视口，只滚一次，不粘住。没有第 n 个块时只出提示条，滚动留在原地。

**正文行里夹着行内公式。** 行内公式仍留在这个正文行里，不单独变成上面的第 n 块。按普通正文的序号找到该行。文字仍等于 `loc.text` 就高亮并粘住。文字已经因为 KaTeX 对不上时，出现现有提示条，把该行滚进视口，只滚一次，不粘住。序号超出时只打开文件。

## 清理和出错

1.6 秒到时：撤掉高亮和提示条，还原那些撤掉后不会把 `scrollLeft` 夹回去的临时样式。粘住监听，以及为避免横跳留下来的 overflow 和 `scrollLeft`，都留着。

下一次定位或预览卸载：先做完上面这些，再卸下粘住监听，并还原留下来的 overflow 和 `scrollLeft`。下一次定位开始前就卸监听。卸下之后的回调不再改滚动。

粘住回调里，Range 还在文档中就只补垂直滚动。Range 断开，并且这行是被 mermaid 或公式换掉的：卸下监听，改出提示条，把替换后的块滚进视口一次，1.6 秒从提示条出现重新算。Range 因其他原因断开：只卸监听。回调抛错：卸下监听，页面停在原地，已经加上的高亮留给原来的计时器。

分类时 `getComputedStyle` 抛错，仍退回滚动加高亮。滚动或插入提示条时抛错：清理现场并返回空。`preview-pending` 仍由定位 effect 摘掉。

## 测试

用现有 jsdom 桩。`ResizeObserver` 由测试手写，回调由测试触发。

`web/src/lib/search-locate.test.ts`

- 内容变高后，行顶仍在视口上沿往下 44px。差值为 0 时不写 `scrollTop`。粘住回调不改 `scrollLeft`。
- 停止条件已经满足时立刻卸下监听。尚未满足时，最后一次变高先补滚动再卸。视口 400px 以外的 mermaid 源码块还在时可以卸。
- 1.6 秒后高亮和提示条消失，监听还在。撤掉 overflow 会把 `scrollLeft` 夹回去时，这一对留着。下一次定位卸监听，并还原这对 overflow 和 `scrollLeft`。
- Range 被换成 `figure.mermaid-block` 后出提示条，滚到该块一次，1.6 秒从这时重算。回调抛错后不再改滚动，高亮留给原计时器。Range 因其他原因断开时只卸监听，不出提示条。
- `previewSource` 路径一致时，图已换成 `figure.mermaid-block`，后面的正文行仍按序号高亮。同一句话出现两次时，落到第二次。
- 行在已经渲染的公式里：提示条，滚到该公式，没有高亮。正文里的行内公式被改写：提示条，滚到该行，不粘住。块内第 k 行的文字对不上时只打开文件。
- 路径不一致、源行文字和 `loc.text` 不同、序号对不上且不是公式或 mermaid、或读取抛错：返回空，没有高亮，也没有提示条。

`web/src/features/preview/PreviewPane.test.tsx`

- HTML 换页且这次带定位：加载完成后 `preview-pending` 还在，定位滚动写完才去掉。
- 没有定位请求时，加载完成就去掉。
- 文档拿不到、`revealSearchLine` 返回空或抛错时也去掉。
- 路径或就绪代数还没对上时不去掉。
- 同一份 HTML 再点另一条时，不重新加上 `preview-pending`。

`web/src/md/MarkdownViewer.test.tsx`

- `paintFast` 和 `paintReload` 画上内容后，预览窗口的 `previewSource` 是 `{ path, html }`。`html` 是写进 `#content` 的那一串，不是增强之后的 DOM。
- 换到另一篇 Markdown 后，`path` 和 `html` 一起换成新的。
