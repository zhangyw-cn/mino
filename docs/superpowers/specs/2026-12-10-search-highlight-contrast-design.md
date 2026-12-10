# 全文搜索：提高跳转高亮对比度，并为不可见行提供可见呈现

**Date:** 2026-12-10
**Status:** Approved
**Scope:** 点击全文搜索的一条片段并跳到预览后，整行仍是浅底，命中词改为实心强调色并换成与之对比的字色，约 1.6 秒后撤掉。已经占位但看不见的正文，在这 1.6 秒里就地显出再高亮，到时恢复。没有盒子，或一显示就会重排、变成模态的正文，不改布局，在预览视口上沿提示整行，同样约 1.6 秒。Markdown 与 HTML 都做。

这只改 `2026-12-09-search-jump-highlight-design.md` 里的高亮颜色，并补上不可见行的呈现。定位、`loc`、打开文件和 `details` 的行为沿用那份设计。

## Problem

跳转高亮现在是强调色 15% 的整行底和 35% 的命中词底，字色不动。深色画布上这层颜色贴着背景。索引按标签抽取正文，`hidden`、`display: none`、`visibility: hidden`、`opacity: 0`、未打开的 `dialog` 和 `popover` 里的字仍会进索引。点中这些位置时，CSS Highlight 涂不出来，滚到零尺寸节点也看不到字。

## Goals

1. 看得见的命中：整行铺强调色 32% 的浅底；预览文档处于浅色主题时用 24%。命中词铺实心强调色，字色用画布色。行内其余文字不改色。约 1.6 秒后撤掉，滚动位置留下。
2. 占位但看不见的命中：这 1.6 秒里只放开可见性和裁切，在原位置用同一套高亮。到时恢复。
3. 没有盒子，或一显示就会重排、变成模态的命中：不改布局，不往零尺寸节点滚动。预览视口上沿提示整行，命中词用同一套反色，约 1.6 秒后去掉。
4. 对不上时文件照常打开，不滚动，不高亮，不出提示。

## Non-Goals

- 把 `script`、`style`、`head`、`template`、`svg`、`iframe` 纳入索引
- 索引或呈现 `alt`、`title`、`placeholder`、`input` 的值
- 源文件行号、列号，点文件行也跳转，改片段窗口、`loc` 的形状、Go 侧或查询接口
- 新增 `postMessage`，或往正文里插入 `<mark>`
- 打开 `dialog` 或 `popover`，删掉 `hidden`，修改 `display`、宽高或位置
- 高亮或提示留过 1.6 秒，或给提示条加关闭按钮
- 等代码高亮、公式或 mermaid 完成后再定位
- 穿过 shadow root
- Quick Open、资源文件、未索引文件

## 行为

点片段且 `loc` 合法时，打开文件的方式不变。预览就绪后仍由 `revealSearchLine` 定位。祖先 `details` 先打开，并保持打开；这一步不记入 1.6 秒后要恢复的样式。然后再分类。

**看得见。** 按现有规则滚动，行顶对齐到预览视口上沿往下 44px。整行与命中词用下面的高亮。1.6 秒后撤掉颜色。

**占位但看不见。** 只改造成看不见的那些内联样式，不改 `display`、宽高，不删 `hidden`，不打开 `dialog` 或 `popover`。字可以画出原来的盒子。然后用同一套滚动和高亮。1.6 秒后样式和高亮一起恢复。

**提示条。** 页面布局不动。有符合条件的可见祖先才滚动到那个祖先，没有则停在原地。预览视口上沿放一条提示，不占文档流，1.6 秒后去掉。隐藏的正文不再注册 Highlight。

再点另一条时，上一处的高亮、临时样式和提示立刻去掉，再处理新的这一条。计时从最终呈现放上页面开始，不从被替换掉的那次尝试开始。一次定位只留一种最终呈现。

## 判定

从整行 Range 的起点向上走。起点是文本节点时，从其父元素开始。走到 `ShadowRoot` 或 `Document` 为止。先套上的规则生效。元素自身也要看。

**提示条**，任一祖先符合下面任一条：

- `dialog` 且 `open` 为 false
- 带 `popover` 属性，且不匹配 `:popover-open`。`matches` 抛错时视为未打开
- 带 `hidden` 属性，包括 `hidden="until-found"`
- 计算出的 `display` 为 `none`
- 计算出的 `content-visibility` 为 `hidden`
- 计算出的 `visibility` 为 `collapse`，且 `getBoundingClientRect().height` 为 0

`content-visibility: auto` 不单列。它继续按滚动和最后的相交检查处理。已打开的 `dialog`、已打开的 `popover` 不因该属性走提示条。

**就地显出**，没有走上一段，且任一祖先符合下面任一条：

- 计算出的 `visibility` 为 `hidden`
- 计算出的 `visibility` 为 `collapse`，且 `getBoundingClientRect().height` 大于 0
- 计算出的 `opacity` 为 0。只认数值 0，不把 0.01 算进去
- 有布局盒子，但被祖先的 `overflow: hidden`、`overflow: clip`、非 `auto` 的 `clip`，或不是 `none` 的 `clip-path` 裁切，且这行的客户矩形与该祖先的边框盒没有正面积相交。有布局盒子是指 `getClientRects()` 里至少有一项宽度或高度大于 0。每一个这样的祖先都要改

`overflow: auto` 和 `overflow: scroll` 仍交给现有的滚动，不把它们改成 `visible`。仅仅因为还没滚进视口，不算裁切。

**其余**走现在的滚动和高亮。

就地显出只写下造成该问题的内联属性，并记下原值：`visibility` 写成 `visible`，`opacity` 写成 `1`，裁切祖先的 `overflow` 写成 `visible`、`clip` 写成 `auto`、`clip-path` 写成 `none`。不使用 `!important`。

就地显出路径在复查通过之后才注册 Highlight。写上并滚动之后再查一次。若 `visibility` 仍是 `hidden` 或 `collapse`、`opacity` 仍是 0、`display` 仍是 `none`，或这行没有任何一个客户矩形与预览窗口视口有正面积相交，此时还没有注册 Highlight。收回刚才的内联样式，再按提示条的规则滚动一次，然后只出提示条。正面积相交指两个矩形交集的宽度和高度都大于 0。`getClientRects()` 里面积为 0 的项不算。视口是预览 `window` 的 `innerWidth` 与 `innerHeight` 构成的矩形，原点在视口左上角。

## 高亮与提示条

高亮仍用 CSS Custom Highlight，名字仍是 `mino-search-line` 和 `mino-search-hit`。每次呈现都按当前预览文档重写 `style[data-mino-search-highlight]` 的文本，不因为标签已经存在就留下上一次的百分比。

默认：

```css
::highlight(mino-search-line) {
  background-color: color-mix(in srgb, var(--mino-accent, #4493f8) 32%, transparent);
}
::highlight(mino-search-hit) {
  background-color: var(--mino-accent, #4493f8);
  color: var(--mino-bg-canvas, #0d1117);
}
```

预览文档根元素 `getAttribute("data-theme")` 等于 `light` 时，整行的 32% 改成 24%。实现里用这个读取，源码中不出现 `data-theme=` 这种赋值写法，以通过现有的「源码不设置 data-theme」检查。命中词字色仍是 `--mino-bg-canvas`；浅色主题里该变量是白色。文档没有这些变量、也没有该属性时，用上面的回退，也就是深色这一套。工作台当前不给预览设置该属性，所以现在的预览走 32%。

命中 Highlight 的 `priority` 设为 1，整行设为 0，让命中词的底色和字色盖住整行浅底。运行环境没有 `priority` 时跳过赋值。

提示条是插在预览 `documentElement` 下的 `div[data-mino-search-callout]`，`pointer-events: none`，`position: fixed`，`top: 12px`，`left: 16px`，`right: 16px`，`z-index: 2147483646`。内边距 10px 12px。背景、边框、前景、弱化字、阴影、圆角、说明字号和正文字号用对应的 `--mino-*` 变量，并带上下面这些回退：`--mino-bg-overlay` 为 `#151b23`，`--mino-border` 为 `#3d444d`，`--mino-fg` 为 `#e6edf3`，`--mino-fg-muted` 为 `#9198a1`，`--mino-shadow-overlay` 为 `0 8px 24px rgb(1 4 9 / 40%)`，`--mino-radius-control` 为 `6px`，`--mino-text-caption` 为 `11px`，`--mino-text-prose` 为 `16px`，`--mino-leading-prose` 为 `1.6`。说明文字是「此行在页面上不可见」。

正文用 `loc.text` 和过滤后的 `loc.ranges` 建文本节点，不把字符串当 HTML 解析。区间按 `start` 升序。重叠时保留先出现的，丢掉与它相交的后一个。滤完为空时只有整行，没有命中词节点。整行元素的底色与 `::highlight(mino-search-line)` 相同，命中词元素的底色和字色与 `::highlight(mino-search-hit)` 相同。提示条不依赖 Highlight API。

提示条路径的滚动目标，是从命中元素向上第一个同时满足这些条件的元素：不是 `html` 或 `body`，边框盒宽度和高度都大于 0，计算出的 `display` 不是 `none`，`visibility` 不是 `hidden` 或 `collapse`，`opacity` 不是 0。用它的边框盒按现有 44px 规则滚动。没有这样的元素就不滚动。

清理函数恢复内联样式、删除提示条、删除两个 Highlight 和那份 style。原来没有某项内联值的，用 `removeProperty` 去掉这次写上的属性。元素已不在文档里就跳过。这个函数可以连续调用，第二次不起额外作用。1600ms 到期、下一次定位、组件卸载，都调用它。常量仍是 `SEARCH_HIGHLIGHT_MS`。

没有 `Highlight` 或 `CSS.highlights` 时，看得见和就地显出的路径仍打开 `details`、修改可见性并滚动，只是不注册高亮、不插入高亮 style。提示条照常出现。

## 失败

`locateSearchLine` 失败时，`revealSearchLine` 返回 `null`，不滚动，不改样式，不出提示条。`PreviewPane` 对不上、`preview-error`、显示路径还没对齐时的行为不变。

判定、改样式、滚动、注册高亮或插入提示条时抛错：`revealSearchLine` 自己接住，先清理已经写下的临时样式和提示条，再返回 `null`。不把异常抛给 `PreviewPane`。读取 `contentDocument` 的异常仍由 `PreviewPane` 现有的 `try` 接住，那种情况不调用 `revealSearchLine`。`getComputedStyle` 抛错时不改样式、不出提示条，退回现在的滚动和高亮；这一步再抛错，则同样清理并返回 `null`。

## 文档

`docs/search.md` 的查询一节里，描述点击上下文行的那句改成：

> 点击上下文行，或在上下文行上按 Enter，打开该文件并滚到预览里的对应可见行。整行铺浅底，命中词用实心强调色并改成与之对比的字色，约 1.6 秒。这一行没有盒子，或一显示就会重排、变成模态时，不改布局，在预览视口上沿提示整行，同样约 1.6 秒。占位但看不见的，就地显出后再高亮，到时恢复。对不上时只打开文件。

快捷键一节里，上下文行那句改成：上下文行上按 Enter，打开该文件并滚到预览里的对应可见行。整行铺浅底，命中词用实心强调色并改成与之对比的字色，约 1.6 秒。这一行没有盒子，或一显示就会重排、变成模态时，不改布局，在预览视口上沿提示整行，同样约 1.6 秒。占位但看不见的，就地显出后再高亮，到时恢复。对不上时只打开文件。文件行那句不动。

限制里那条改为：不提供源文件行号。预览正文与索引不一致，或公式、mermaid 已经改写 DOM 时，只打开文件，不高亮，也不出提示。

## Testing

`PreviewPane` 的现有定位测试保持不变。Go 和 `fulltext.ts` 的解析不改，不加测试。

`web/src/lib/search-locate.test.ts`：

- 已有的 details 用例仍打开 `details`、注册两个高亮，并在 1600ms 后清除。样式断言改为默认整行 32%、命中词底色为强调色、字色为画布色。把预览文档根元素的 `data-theme` 设为 `light` 时，注入样式里的整行是 24%。
- `visibility: hidden` 与 `opacity: 0`：呈现期间内联值被改成可见，注册高亮，没有提示条。1600ms 后恢复；原来没有内联值的，属性被去掉。
- `visibility: collapse` 且 `getBoundingClientRect().height` 大于 0：就地写成 `visible` 并高亮。高度为 0：只出提示条。
- `display: none`、`hidden`、未打开的 `dialog`、`content-visibility: hidden`：不改这些属性，不注册高亮，出现 `[data-mino-search-callout]`，文本是整行。1600ms 后提示条消失。`popover` 用带该属性且不匹配打开态的元素。
- 同一元素既 `display: none` 又 `visibility: hidden`：只出提示条，不改 `visibility`。
- 裁切且放开后矩形与视口相交：放开每一个造成裁切的祖先，复查通过后注册高亮。放开后仍不相交，或写出样式后 `visibility` 仍是 `hidden` 或 `collapse`、`opacity` 仍是 0、`display` 仍是 `none`：此时没有注册高亮，收回临时样式，再按提示条规则滚动，只出提示条。
- 没有 Highlight API：`visibility: hidden` 仍被改成可见并滚动；`display: none` 仍出提示条。
- `loc.ranges` 为空：提示条有整行，没有命中词元素。`loc.text` 含 `<b>` 时，提示条的文本里能看到这几个字符，没有对应元素。
- 清理函数连调两次不抛错。第二次定位立刻去掉上一条提示条。正文对不上时返回 `null`，不滚动，不出提示条。
- `getComputedStyle` 抛错：不出提示条；滚动和高亮仍按现有路径尝试。

`web/src/styles/no-raw-color.test.ts` 在检查 `search-locate.ts` 之前，去掉下列整段回退，其余原始颜色仍算违规：

- `var(--mino-accent, #4493f8)`
- `var(--mino-bg-canvas, #0d1117)`
- `var(--mino-bg-overlay, #151b23)`
- `var(--mino-border, #3d444d)`
- `var(--mino-fg, #e6edf3)`
- `var(--mino-fg-muted, #9198a1)`
- `var(--mino-shadow-overlay, 0 8px 24px rgb(1 4 9 / 40%))`

`cd web && npm test` 覆盖这些用例。

## 单元

| 单元 | 做什么 | 依赖 |
|---|---|---|
| `web/src/lib/search-locate.ts` | 分类、临时显出、重写高亮颜色、插入并清除提示条 | 现有 `locateSearchLine`、DOM |
| `web/src/lib/search-locate.test.ts` | 覆盖 Testing 一节列出的行为 | `search-locate` |
| `web/src/styles/no-raw-color.test.ts` | 只放行列出的 `var()` 回退 | 无 |
| `docs/search.md` | 写上新的高亮、就地显出和提示条 | 无 |

`PreviewPane` 继续调用 `revealSearchLine`，清理函数的用法不变。
