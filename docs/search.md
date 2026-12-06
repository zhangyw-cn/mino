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

只索引页面上能看到的正文。`script`、`style`、`noscript`、`template`、`svg`、`head` 与 `iframe` 的子树整段跳过；`<br>` 与块级元素（`p`、`div`、`li`、`tr`、`h1`–`h6`、`pre` 等）边界断行。HTML 实体在解析时解码。

Markdown 的索引来自 `.mino/cache/html/` 里 prerender 的消毒 HTML，与预览看到的内容一致。代码块与 mermaid 源码块属于可见文本，会一起索引。

不索引 `.js`、`.css` 或其它附属资源文件。

## 查询

- 空白分隔的多个词是 AND：都要出现在同一行里。
- ASCII 双引号包起来的是短语：词项必须按顺序相邻出现。
- 拉丁词按词切分并转小写，`_` 与 `-` 是分隔符，所以 `preview_width` 拆成 `preview` 与 `width`。单独一个拉丁词如果不少于两个字符，还会匹配以它开头的词：`previ` 能命中 `preview`。短到会展开出几十个词时，退回整词匹配。
- 中文按 **bigram** 切分：`全文搜索` 索引成 `全文`、`文搜`、`搜索`。搜 `搜索` 能命中 `全文搜索`；代价是搜 `文搜` 也会命中 `全文搜索`，因为没有词典，两个相邻汉字就是同一个词项。单独一个汉字会命中所有包含它的词，所以「数据库连接池」里搜「库」能找到这篇。

输入后 250ms 自动查询，`Enter` 立即查询。中文输入法组字过程中不查询，上屏后 250ms 自动查询，不需要按回车。结果按文件分组，每组显示匹配数与最多 5 条带高亮的上下文行。点击文件行展开或收起，点击上下文行打开该文件。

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

结果最多 20 个文件、每个文件 5 条片段，片段前后各留 40 个字符。查询串超过 200 个字符时只使用前面这一段。候选文件很多时，只对词频最高的 80 个做逐行扫描。浏览器取消请求后，服务端会在下一个文件之前停下来。

`GET /api/meta` 的 `fulltext` 字段表示索引开关的当前状态。

## 快捷键

`Ctrl+Shift+F`（macOS 上 `Cmd+Shift+F`）打开搜索视图并聚焦输入框。焦点已经在输入框里时再按一次收起；焦点在结果里时，再按一次回到输入框。预览 iframe 内的按键同样生效，因为预览与工作台同源。结果列表里用上下键移动，`Enter` 打开当前文件。

## 限制

- 这里不做文件名匹配。按文件名找文件仍用 Quick Open（`Ctrl/Cmd+P`）。
- 不给行号，也不滚动到预览里的对应位置：Markdown 的可见行与源文件行不对应。
- watcher 起不来时索引只在启动时建立一次，之后磁盘变化不再反映到搜索结果里。
- 索引与 prerender 缓存各存一份文本，`.mino/` 会因此变大。倒排表通常比提取出的文本再大几倍；按默认 200 MiB 上限，进程里的索引可能到 1 GB 左右。
- 调大单文件上限后，之前只索引了一部分的文件会重新索引。调低总量上限后，一次编辑如果放不进新的上限，旧条目会被丢掉，腾出空间后再试被跳过的文件。
- 手改配置关掉索引后，下次启动会删除 `.mino/index/fulltext/`。
