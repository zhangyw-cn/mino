# Markdown 预览：front matter 显示为元数据卡片

**Date:** 2026-12-19
**Status:** Proposed
**Scope:** 文件开头由 `---` 包起来的 YAML front matter，在 Markdown 预览里显示成正文上方的一块元数据卡片。标题、标签和其他字段都显示，样式与正文区分。只做展示，不改文件，不改 HTML 预览。

## Problem

现在的渲染器是 goldmark GFM，没有 front matter 处理。开头的 `---` 被当作分隔线，结尾的 `---` 被当作 Setext 标题下划线，中间的 `title: …`、`tags: …` 变成二级标题：原始 YAML 被当成正文，还进了右侧大纲。空的 `---\n---` 只剩两条横线。元数据读不到，也没法和正文分开看。

## Goals

1. 文件开头的 YAML front matter 在预览正文上方显示成一个独立区块。每个字段一行：键名一列，值一列；数组（例如 `tags`）的每一项显示成小胶囊。
2. 区块视觉上不属于正文：用现有 `--mino-*` 变量做底色、边框、圆角和次要的前缀字体，文案内容不变。
3. 元数据不产生 `h1`–`h3`，不进右侧大纲；不参与公式预处理。
4. 空块 `---\n---` 去掉，不显示空卡片。YAML 解析失败或顶层不是映射时，整篇按原样走普通 Markdown，不吞内容。

## Non-Goals

- 支持 TOML（`+++`）或其他 front matter 格式
- 编辑、折叠、排序、隐藏元数据；标签可点击或作为搜索链接
- 把 `title` 提升为页面标题，或删掉正文里已有的 H1
- 改搜索语义（元数据随可见正文一起被索引，沿用现状），改 HTML 预览，或改 `/api/raw/`
- 前端解析 YAML

## Approaches

- **A. 服务端预渲染（选了这个）**：在 `internal/prerender/markdown.go` 调 goldmark 之前切出 front matter，用 Go 解析 YAML，生成一段 HTML 放在正文前面，再走现有的 bluemonday 清洗和缓存。样式写在 `web/src/md/viewer.css`。缓存、搜索、速览首屏都只认服务端 HTML，这里做一次，所有路径一致。
- **B. 前端解析**：服务端输出原始 YAML 占位块，viewer 里再解析、建卡片。要多一个浏览器端 YAML 解析器和一套首屏占位，搜索索引里的元数据形状还得另处理。和现有预渲染架构相背，放弃。

## 解析

- 只认文件第一行是 `---` 的块（可带 UTF-8 BOM，行尾可带 `\r` 和空白）。闭合行是下一条 `---` 行。没有闭合行就按普通 Markdown。
- 解析引入 `gopkg.in/yaml.v3`，读成 `yaml.Node`，保留键的顺序和原始键名。顶层必须是映射。
- 字段按文件里的顺序显示，键名照原样（`title` 就显示 `title`）。标量显示文本；序列显示为可换行的一排条目，标量项是小胶囊。更深的嵌套按缩进文本显示，不丢结构。
- 值里的字符全部转义，元数据不是可信 HTML。清洗策略如缺少 `dl` / `dt` / `dd` / `span` 等元素，就补进白名单；`class` 本来就全局允许。
- 切出 front matter 后，正文才交给 `PreprocessMath` 和 goldmark。

## 渲染与样式

- 生成的片段是元数据区块加渲染后的正文：

```html
<div class="frontmatter">
  <dl class="frontmatter-fields">
    <div class="frontmatter-field">
      <dt class="frontmatter-key">title</dt>
      <dd class="frontmatter-value">我的笔记</dd>
    </div>
    <div class="frontmatter-field">
      <dt class="frontmatter-key">tags</dt>
      <dd class="frontmatter-value">
        <span class="frontmatter-tag">sre</span>
        <span class="frontmatter-tag">值班</span>
      </dd>
    </div>
  </dl>
</div>
```

- 没有字段时整块不生成。
- 样式放在 `viewer.css`，挂在 `.markdown-body .frontmatter` 下：次要底色、淡边框、圆角和内边距；键名用界面小字和次要颜色，值用正文字号；胶囊用现有强调色或边框变量。只用 token，不写颜色字面量（已有测试会拦）。
- 渲染器 id 从 `markdown-gfm-v3` 升到 `markdown-gfm-v4`，旧缓存和全文索引分片自动重建。

## 索引与大纲

全文搜索从预渲染 HTML 提取可见文本。元数据是可见的，所以标题、标签会被索引，不需要改 `internal/fulltext`。`dl`/`dt`/`dd` 本来就会断开行，搜索跳转能落在元数据文本上。大纲只取 `h1`–`h3`，区块里没有这些元素。刷新和原地换文件仍走原来的页面替换，区块随 HTML 一起出现。

## 验证

- Go：标题和标签渲染成卡片；顺序和键名保留；数组成胶囊；空块被去掉且没有空卡片；没有闭合行、YAML 报错、顶层不是映射都回退到普通渲染；值里的 HTML/脚本被转义或清洗；正文中的 H1 仍在、元数据不进大纲元素集合；只有正文参与公式预处理。
- 渲染器 id 的断言随 v4 更新。
- 前端：预览里的元数据区块不产生大纲条目，并且不干扰高亮、公式、Mermaid 的增强。
- 手工：带 `title`、`tags` 的文件与 `---\n---` 空块各看一次，宽窄宽度下都正常。

## 留给实现

- 卡片的具体间距、键名列宽、胶囊配色，用既有 token 微调。
- 空值字段、标量非字符串（数字、日期、布尔）和嵌套值的具体文本形态。
- 解析器的边界用例清单和测试表。
