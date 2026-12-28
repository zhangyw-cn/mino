# 覆盖式滚动条（重点：目录树）

**Date:** 2026-12-29
**Status:** Approved
**Updated:** 2026-12-29 (pointer hit-testing, drag cancellation, observer coverage, ref cleanup, prop typing)
**Scope:** 给应用本体里的纵向滚动区换一套覆盖式滚动条：目录树所在的侧栏、搜索结果、设置页阅读列、快速打开的结果列表。滚动内容、滚动位置、键盘操作、行高和现有语义都不改。

## Problem

应用里没有自定义滚动条，所有区域都用浏览器原生滚动条。深色背景下原生滚动条轨道和滑块很亮，在 260px 的窄侧栏里尤其显眼，并且固定占掉十几像素宽度，目录树可用的横向空间被压缩。搜索、设置、快速打开也是同一问题。

参考最近 VS Code 的滚动条：平时藏在内容上面，鼠标进入滚动区、滚动或键盘操作时才淡入；滑块窄，轨道消失，不占布局宽度。

## Goals

1. 目录树所在的侧栏滚动区使用覆盖式纵向滚动条：平时不可见且不拦截指针；指针停在滚动区内、发生滚动、键盘焦点进入或拖动滑块时淡入；停止操作后淡出。
2. 可见滑块宽 6px，最小长度 24px，不显示轨道，右边距和上下边距 2px；拖动滑块可以改变滚动位置。覆盖层不占布局宽度，出现时行位置不跳动。
3. 复用同一个组件处理侧栏、搜索结果、设置阅读列、快速打开列表。各区域原有的内容、滚动、键盘、焦点和可访问名称不变。
4. 颜色只走主题 token，深色和浅色 token 块都定义，不自定主题色。

## Non-Goals

- 横向自定义滚动条。这些区域是纵向滚动区；内容靠换行、截断或宽度约束避免横向溢出，不能依赖横向滚动条。
- 预览文档 iframe 内部的滚动条（`viewer.css` 管的那份文档），以及文档里的代码块、表格、Mermaid 图。它们仍是原生滚动条。
- 点击轨道翻页、双击轨道跳转、滚动条上的键盘快捷键。
- 滚动行为、行高、虚拟滚动、键盘导航、触屏滚动的现有逻辑。
- 新主题、新的强调色，或给应用外壳加浅色切换开关。

## Anti-Goals

- 覆盖层在不可见时仍挡住树行或列表项的点击。
- 出现时推动内容、改变行宽，或让滚动位置变化。
- 用自定义的滚轮、键盘、触摸处理替代浏览器滚动。浏览器原生的滚动、键盘和辅助技术行为必须保留。
- 让各浏览器看起来不一样。目录树在 Chrome、Safari、Firefox 里应是同一种外观和时机。

## Constraints

- 前端没有新增依赖；继续用 React 19、Tailwind v4、vitest + Testing Library。
- `web/src/styles/no-raw-color.test.ts` 禁止在 `src` 里写颜色字面量；颜色值只能进 `index.css` 的 token 块。`index.css` 的 `@layer components` 段被测试禁止出现 `--mino-fg-subtle`，派生色也要注意位置。
- 应用本体目前固定深色；`[data-theme="light"]` 已有完整 token 块给预览文档和以后使用。新增 token 深浅两边都要给值，并补进 `interactive-variants.test.tsx` 的 `THEME_TOKENS`。
- 目录树侧栏宽 260px，行高 22px；搜索和快速打开的结果元素分别是 `ul`，带 `role`、`aria-label`、`id` 或外部 ref。外层壳不能改变这些元素的标签和语义。
- 原滚动区可能带 `hidden`、`inert`、`ref`、`onKeyDown`、`aria-hidden`。封装必须原样传给滚动元素。
- 滚动区可能处在 `flex-1`、`min-h-0` 布局里，也可能只有 `max-height`（快速打开）。封装不能假设自己就是滚动元素。
- 浏览器原生滚动必须保留：滚轮、触控板、触摸、PageUp/PageDown、方向键、查找、焦点滚动进视口。
- jsdom 没有布局。几何计算要能直接测纯函数，交互用 mock 掉的尺寸和事件测。

## Approaches

1. **收窄并美化原生滚动条。** `scrollbar-width: thin` / `scrollbar-color` 给 Firefox，`::-webkit-scrollbar` 给 Chrome/Safari，悬停时换颜色，滚动时用一小段 JS 上色。改动最小，但滑块仍然占 6–8px 布局宽度，Firefox 不能精确控制宽度，淡入淡出跨浏览器不一致，也做不到“平时不占宽度”。放弃。
2. **自绘覆盖式滑块。** 隐藏原生滚动条，在滚动元素外面包一层相对定位容器，叠一条绝对定位的滑块；用 JS 同步滚动位置，自己处理悬停、滚动、焦点和拖动。尺寸、颜色、出现时机完全可控，并且真正不占布局宽度。**选这个。**
3. **引入 OverlayScrollbars 一类的现成库。** 行为成熟，但为一个滚动条新增依赖，还会替换现有的 DOM 包裹层，和这个仓库精简依赖的风格不符。放弃。

## Design

### 组件位置与结构

新增 `web/src/components/ScrollArea.tsx`，导出 `ScrollArea`。它渲染：

- 外层 `div`，`relative`，接收 `wrapperClassName`；
- 内层滚动元素，默认 `div`，也可用 `as="ul"`。它接收 `className` 及原有的所有属性（`ref`、`id`、`role`、`aria-label`、`hidden`、`inert`、`onKeyDown` 等），并自动带隐藏原生滚动条的类；
- 一个绝对定位的覆盖层，`aria-hidden`，不进入 Tab 顺序，作为外层 `div` 的最后一个子元素，位置与内层滚动元素的可视框一致。

外层容器必须和内层滚动元素一样高，覆盖层才对齐。调用方把原先给滚动元素的 flex 占位挪到外层（`min-h-0 flex-1`），滚动元素补 `h-full`。快速打开这类只有 `max-height` 的场景，`max-height` 留在 `ul` 上，外层跟着 `ul` 的高度走。

滚动元素原有的外部 ref 需要转发并与内部 ref 合并（搜索结果已经用 `listRef` 做方向键导航）。callback ref 返回的清理函数要转发；卸载时按 React 19 的约定调用清理函数，或在没有清理函数时传 `null`。`as` 变化时外层要重新挂监听和观察器。覆盖层只允许在已有滚动元素上增加外层和滑块，不改变 `ul` 的子节点结构。

### 隐藏原生滚动条

`index.css` 里加一个组件类（名字由实现定，例如 `.mino-scrollbar-hidden`）：

- `scrollbar-width: none`；
- `::-webkit-scrollbar { display: none }`。

所有被 `ScrollArea` 包裹的滚动元素自动使用它。原生滚动条消失后，侧栏多出的十几像素归内容使用；这是预期收益，不是布局 bug。

### 尺寸与位置

覆盖层占据滚动元素可视区域，滑块本身 6px 宽：
- 距右边缘 2px，距上下边缘各 2px，圆角 3px；
- 可抓取区域是可见滑块的矩形：12px 宽抓取条贴右边缘，可见的 6px 滑块因此左侧透明区 4px、右侧透明区 2px；只有覆盖层可见时才会命中，不可见时不接收指针；
- 滑块长度按轨道高度和内容比例算，最小 24px，不超过轨道高度；
- 滑块位置按 `scrollTop / (scrollHeight - clientHeight)` 映射到可移动范围；
- `scrollHeight <= clientHeight`（容差 1px）时不显示封面层；
- 使用 `transform` 移动滑块，避免每帧布局。

几何计算写成纯函数（输入 `scrollTop`、`scrollHeight`、`clientHeight`、轨道高度，输出滑块长度和偏移；以及拖动时的反向换算），供组件和测试共用。

### 外观

不画轨道。滑块颜色用两个新 token：

- `--mino-scrollbar-thumb`：静止可见时的滑块色，由低对比文字 token 与透明混合得到；
- `--mino-scrollbar-thumb-hover`：悬停、拖动时的滑块色，比静止时更明显。

深色和 `[data-theme="light"]` 两个块都定义，具体混合比例由实现时按对比度调，但要保证静止色不与正文抢眼、悬停色仍能看清。悬停/拖动变色用短过渡。

### 什么时候出现

「可见」是几个条件之和：

- 指针在外层容器内：整个悬停期间保持可见；
- 最近一次活动在 800ms 内：范围滚动、`focusin` 进入滚动元素、开始拖动；
- 正在拖动滑块。

800ms 后若指针不在容器内、也没有拖动，就开始淡出，过渡 150ms。`focusin` 只算一次活动，不算持续可见：点一下树行让焦点停在树上，滑块不会一直挂着，键盘操作引起滚动时再由滚动事件续上。`prefers-reduced-motion: reduce` 时去掉淡入淡出，出现/隐藏时机不变。

不可见时覆盖层整体 `pointer-events: none`，不阻挡树行和列表项；轨道区域不响应点击。可见时的抓取机制分两种指针：

- 细指针设备（鼠标、触控板）：绘制滑块和抓取条始终 `pointer-events: none`，滚轮事件落到下方的滚动元素，点击也不会被透明区域挡住；拖动由外层容器按滑块矩形命中来启动。
- 粗指针设备（触摸）：抓取条在可见时接收指针并带 `touch-action: none`，保留触摸拖动。容器其他区域仍由浏览器处理触摸滚动。

### 同步与更新

- `scroll` 事件里更新滑块位置；用 `requestAnimationFrame` 合并同一帧的多次更新。
- 用 `ResizeObserver` 监听滚动元素尺寸变化，用 `MutationObserver` 监听其子树增删、文本变化和属性变化（展开/收起目录、搜索结果刷新、切换视图都会改变内容高度）。两者在下一帧重新测量。
- 元素从 `hidden` 变回可见、从无溢出变为有溢出、从有溢出变为无溢出时都要重新计算，必要时显示或移除覆盖层。
- 几何和可见性只有真正变化时才更新状态，重复滚动不触发新的渲染。
- 卸载时清理 scroll、pointer、window blur 监听、定时器、rAF 和两个观察器。
- 滚动监听 passive，不拦截原生滚轮和触摸。

### 拖动滑块

- 拖动在外层容器上开始：主按键按下且落点在可见滑块矩形内时才抓取。细指针下事件目标通常是滚动元素或内容，粗指针下是抓取条。记录起点位置和当时的 `scrollTop`，并 `setPointerCapture`。
- `pointermove` 按纯函数把位移换算成新的 `scrollTop`，并夹在合法区间内。
- 拖动期间保持可见且用悬停色；`pointerup` / `pointercancel` / `lostpointercapture` 或窗口失焦结束拖动。结束后若指针不在容器内，走 800ms 活动超时。
- 粗指针设备滑块 `touch-action: none`；细指针的拖动由外层命中，滚动元素本身不设 `touch-action`。

### 接入位置

| 位置 | 原滚动元素 | 接入要求 |
|---|---|---|
| 资源管理器/设置分类侧栏（`WorkbenchApp.tsx`） | 侧栏内层 `div`，在搜索视图下是 `flex flex-col`，否则 `overflow-y-auto` | 外层接管 `min-h-0 flex-1`；滚动元素保留原有视图条件的分支并加 `h-full`；`aside` 上的 `aria-hidden`/`inert` 不动 |
| 搜索结果（`SearchPane.tsx`） | 结果 `ul`，带 `listRef`、`aria-label`、方向键处理 | 外层接管 `min-h-0 flex-1`，`ul` 加 `h-full`；`ref`、`aria-label`、`onKeyDown` 继续作用在 `ul` 上 |
| 设置阅读列（`SettingsDetail.tsx`） | 内容滚动 `div` | 外层接管 `min-h-0 flex-1`，滚动元素加 `h-full` |
| 快速打开（`QuickOpen.tsx`） | 结果 `ul`，带 `max-h-[min(420px,50vh)]` | `max-height` 留在 `ul` 上，外层高度跟着它；`role="listbox"`、`id` 和行结构不变 |

预览 iframe 文档、文档内部元素不接。

### 无障碍

- 滚动容器本身仍是原来的 `div`/`ul`，滚轮、键盘、查找、焦点滚动和屏幕阅读器读到的结构都不变。
- 覆盖层和滑块 `aria-hidden`，不可聚焦；键盘用户通过原生滚动来操作。
- 隐藏时不拦截任何点击；出现时的抓取区可以盖住列表最右侧少量像素，这是可见状态下的预期代价。
- 应用的外层容器不新增 `data-theme`（现有测试禁止）。

### 测试

- 纯函数：不同内容比例下的滑块长度、最小长度、偏移和拖动换算，无溢出隐藏的判定。
- 组件：mock `clientHeight`/`scrollHeight`/`scrollTop`，验证溢出时渲染覆盖层、不溢出时不渲染、内容重新变短后覆盖层移除；滚动后可见、超时后隐藏；`pointerenter`/`pointerleave` 控制悬停可见；`focusin` 只触发一次活动；滑块尺寸和位置随滚动更新；拖动改变 `scrollTop` 并夹紧边界；非主键、滑块外按下、滑块失去指针捕获、指针取消、窗口失焦都能正确结束或忽略拖动；文本和属性变化会重新测量；重复滚动不重渲染；`as` 改变后监听重新挂载；卸载后不再响应并断开观察器。观察器和定时器需要 stub，用假定时器测超时。
- 类型：`ScrollAreaProps` 按 `as` 区分，`as="ul"` 时 ref 和元素属性按 `HTMLUListElement` 检查。
- 现有结构断言 `WorkbenchApp.settings.test.tsx` 里「设置页直接子元素有 `overflow-y-auto`」要改成新的嵌套层级后继续验证。
- 样式契约：`interactive-variants.test.tsx` 的 `THEME_TOKENS` 加上两个新 token；现有 `no-raw-color` 测试必须继续通过。
- 手动验证：窄窗口下展开很深的目录，确认没有原生滚动条、树行宽度变大且行位置不跳；悬停、滚轮、方向键、拖动滑块时滑块按约定出现，时间到后消失；搜索、设置、快速打开同样生效；本地能用的 Chrome、Safari、Firefox 各看一遍（当前 Linux 环境至少覆盖 Chrome 和 Firefox），减少动态效果设置下直接出现/消失；控制台无错误。

### 留给实现的决定

- 内部用 hook 还是组件状态实现，以及如何合并外部 ref、如何组织观察器。
- 抓取区用伪元素还是额外元素；具体 `z-index`。
- 两个 token 的混合比例和淡入淡出时长（保持上面的视觉目标）。
- 纯函数放在同一个文件还是单独模块。
