# 搜索结果文件行：目录贴右并从头省略

**Date:** 2026-12-07
**Status:** Approved
**Revised:** 2026-12-08。文件名改为按内容宽度；目录 `text-align: right`，用来盖过按钮继承的 `text-left`；内层双向文字改为 `isolate`，避免把从右向左的目录名倒着画；警告可以在窄行里从末尾省略，匹配数保持可见；文件名、目录和警告共用基线。
**Scope:** 全文搜索结果的文件头收成一行。目录贴在匹配数左侧，宽度有上限，空间不够时从开头省略。树线、蓝色命中、徽章和片段行保持现状。收起后文件行里没有片段摘要。

## Problem

文件头现在占两行：第一行是图标、文件名和匹配数，第二行是目录。侧栏大约 260px，目录独占一行，文件名和命中片段之间被拉开。目录用末尾省略，长路径会先吃掉靠近文件的那一段。

## Goals

1. 文件头是一行，高 22px。树线仍绝对定位在这一行左侧。横排从左到右是文件图标、文件名、目录、匹配数。
2. 文件名按内容宽度显示（flex-grow: 0，flex-shrink: 1，flex-basis: auto，min-width: 4.5em），空间不够时才从末尾省略。
3. 目录只在路径含有 `/` 时出现，贴在匹配数左侧。目录占用文件名放下之后的剩余空间（flex-grow: 1，flex-shrink: 1，flex-basis: 0，text-align: right），最多 42%，可以从开头省略到 0。例如 `…/specs`。
4. 侧栏变窄时目录先让出空间，文件名保持内容宽度，直到空间不够才从末尾省略，下限 `4.5em`。这一行 `overflow: hidden`，不换行，侧栏不出现横向滚动条。匹配数不收缩，留在可视区内。
5. 「仅索引了一部分」留在同一行，位于目录和匹配数之间。行宽够时完整显示；行宽不够时它从末尾省略，先于匹配数让出空间。有目录时不加「 · 」。

## Non-Goals

- 改命中色、树线、徽章样式、片段行缩进和片段高亮
- 改搜索框、结果摘要、索引未开启和搜索失败
- 收起时在文件行里显示第一条片段
- 改 `splitSearchPath`、`GET /api/fulltext`、快捷键和打开文件
- 改快速打开的高亮。`--mino-bg-match` 仍是强调色 35%
- 改「以文件名为主、所在目录为辅」这句。`docs/search.md` 只把收起后的描述改成不显示片段和折叠线

## 文件行

组件仍是 `web/src/features/search/SearchPane.tsx` 里的 `FileRow`。路径仍用 `splitSearchPath`：`docs/a/sample.md` 的文件名是 `sample.md`，目录是 `docs/a`；`sample.md` 的目录是空字符串。

文件按钮的 `title` 仍是完整路径。点击仍是展开或收起。文件行上按 Enter 仍用 `title` 打开文件。默认展开。按钮里只有一条高 22px 的横排，左缘 8px，图标 16px，项与项间距 4px（`gap-1`），右侧留 8px。横排用 `items-baseline`，文件名行高为 `--mino-height-row`，图标和匹配数 `self-center`，文件名、目录和警告的基线对齐。树线仍由现有的 `TreeLines` 画：展开且至少有一条片段时，文件行带文件夹短线；没有片段时不画线。

横排里的文字：

1. 文件名：按内容宽度显示（`flex-grow: 0`，`flex-shrink: 1`，`flex-basis: auto`，`min-width: 4.5em`），空间不够时才从末尾省略。颜色和字号仍是 `text-body text-fg`。
2. 目录：有父路径才渲染。目录占用文件名放下之后的剩余空间（`flex-grow: 1`，`flex-shrink: 1`，`flex-basis: 0`），`max-width: 42%`，`min-width: 0`，最多 42%，可以从开头省略到 0。颜色和字号仍是 `text-caption text-muted`。外层 `overflow: hidden`、`white-space: nowrap`、`text-overflow: ellipsis`、`direction: rtl`、`text-align: right`（盖过按钮继承的 `text-left`）。内层包一层，`direction: ltr`、`unicode-bidi: isolate`，让省略发生在左侧，斜杠顺序保持从左到右，从右向左书写的目录名不被倒转。目录宽度变成 0 时，用 `margin-right: -4px` 抵消它两侧多出来的那一个 `gap`，文件名和匹配数之间仍是 4px。悬停看到的完整路径仍来自按钮的 `title`。横排本身 `overflow: hidden`，不换行。
3. 部分索引：`truncated` 为真时，在目录和匹配数之间放「仅索引了一部分」。`flex-grow: 0`，`flex-shrink: 1`，`flex-basis: auto`，`min-width: 0`，超出从末尾省略。有目录时不加「 · 」，靠 4px 间距分开。没有目录时，这句话紧挨在匹配数左边。
4. 匹配数：仍是现有徽章，只写 `matches` 的数字，`flex: none`，样式仍是 `text-caption`、`border-split`、`bg-subtle`、`rounded-icon`、左右内边距 6px。

目录、警告、徽章按这个顺序排在文件名右侧。三者里第一个实际渲染的那个使用 `margin-left: auto`，把这一组推到右边。没有目录、也没有警告时，徽章自己靠右。

片段行不改：高 22px，左缘 24px，`text-ui text-muted`，命中范围仍用 `splitRanges` 和 `bg-match`。片段按钮的 `title` 仍是片段全文，点击仍打开该文件。收起后不渲染片段，文件行里也没有片段摘要，树线不出现。

## Testing

`web/src/lib/fulltext.test.ts` 的路径拆分不改。

`web/src/features/search/SearchPane.test.tsx`：

- 可见文字仍包含 `sample.md` 和 `docs`。文件按钮的 `title` 仍是 `docs/sample.md`。徽章仍是 `3`。片段按钮的 `title` 仍是片段全文。
- 默认展开时，片段行有 `.mino-tree-lines`。收起后，文件行内没有片段文字，该文件项下没有树线，只剩一个 `[data-search-row]`。
- 目录节点的最大宽度是 `42%`，`flex-grow` 是 `1`，`flex-shrink` 是 `1`，`flex-basis` 是 `0`，`text-align` 是 `right`，外层是从开头省略的那组属性（`overflow: hidden`、`white-space: nowrap`），不再使用会从末尾省略的 `truncate`。文件名 `flex-grow` 是 `0`，`flex-shrink` 是 `1`，`flex-basis` 是 `auto`，并有 `4.5em` 的下限。
- 根文件 `README.md` 不出现目录文字。`truncated` 为真时，同一按钮里有「仅索引了一部分」。该节点 `min-width: 0`、`flex-shrink: 1`，可以从末尾省略。匹配数仍是 `shrink-0`。
- 有目录且 `truncated` 为真时，目录和「仅索引了一部分」是同一行里的相邻节点。警告的文字就是「仅索引了一部分」，没有前导「 · 」。没有片段时不画树线。
- 内层 `unicode-bidi` 是 `isolate`。横排是 `items-baseline`，文件名行高为 `--mino-height-row`，图标和匹配数是 `self-center`。
- 保留：索引关闭时的说明和按钮、防抖、组字、回车、失败状态句、点击片段打开文件。

`cd web && npm test` 覆盖上述用例。Go 测试不需要为本文修改。
