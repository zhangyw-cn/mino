# 全文搜索：预扫描索引与左侧搜索视图

**Date:** 2026-12-05
**Status:** Draft
**Scope:** 为工作区里的 HTML 与 Markdown 建立预先扫描的全文索引，并在左侧新增一个与 Explorer、设置互斥的搜索视图。索引默认关闭，可在设置里开启并立刻生效。现有 `GET /api/search`（按路径子串）保持不变。

## Problem

工作台现在只能按**文件名**找东西：Explorer 是目录树，Quick Open（`Ctrl/Cmd+P`）靠 `web/src/lib/fuzzy.ts` 在文件名上做模糊匹配，`GET /api/search` 也只是在 catalog 的路径集合里做大小写不敏感子串匹配，UI 早就不再调用它。一旦忘了文件叫什么，只能一个个点开预览。

工作区里的文件也不小：`example/` 有自包含 HTML 应用和一份长 Markdown，文档仓库里更是几十份带中文的 spec 与 plan。要在里面找"某一句话写在哪个文件里"，现在没有任何入口。

Markdown 已经有现成的便利条件：`internal/prerender` 在扫描和文件变更时把每份 `.md` 渲染成**已消毒的 HTML**，落在 `.mino/cache/html/`，带源文件指纹（`Renderer` + `SourceSHA256`）。这份 HTML 就是用户在预览里看到的内容，直接拿它抽文本，索引结果与预览一致，也不用再写第二个 Markdown 渲染器。

## Goals

1. 左侧新增搜索视图，快捷键 `Ctrl/Cmd+Shift+F`。与 Explorer、设置共用同一个侧栏槽位，三者互斥。
2. 只索引 HTML 与 Markdown。Markdown 用 prerender 的消毒 HTML 抽文本。
3. 只索页面上能看到的正文：去掉 `script`、`style`、注释、标签；`<pre>`（代码块、mermaid 源码）里能看见的字算正文。
4. 文件新增、修改、删除后，只重建受影响文件的条目，不重扫全库。
5. 索引默认关闭。开启后立刻建索引、立刻可搜，不需要重启 mino。
6. 后台渐进构建：边建边能搜，面板显示已索引与总数。
7. 索引落盘，重启后按文件指纹增量更新。
8. 结果显示每个文件的匹配数与若干条带高亮的上下文行，点一行打开该文件。

## Non-Goals

- 正则、大小写敏感、整词匹配、布尔 OR / NOT 等高级语法
- 精确行号与列号，以及"点结果滚动到预览里的对应位置"
- 索引 `.js` / `.css` / 附属资源文件，或让它们出现在结果里
- 替换或修改 `GET /api/search`、`internal/catalog` 的子串语义
- 多工作区共享索引、远程搜索、跨机器同步
- 搜索历史、保存的查询、搜索结果导出

## 决策记录

| 问题 | 决定 | 理由 |
|---|---|---|
| 引擎 | 纯 Go 自建倒排索引，唯一新增的依赖是已存在的 `golang.org/x/net`（从间接依赖提升为直接依赖） | 仓库依赖很克制；检索需求只有 AND + 短语 |
| 索引文本 | 只索引可见正文 | 索引 JS/CSS 会把结果变成噪声 |
| 结果粒度 | 文件分组 + 匹配数 + 上下文行 | 行号跳转依赖源文件行，MD 的可见行与源行不对应 |
| 落盘 | 每文件一片，带指纹 | 改一个文件只写一片；崩溃只丢正在写的那片 |
| 中文切词 | 拉丁按词、CJK 按 bigram | 不需要分词词典，搜「搜索」能命中「全文搜索」 |
| 配置位置 | 设置 > 工作区 新增分组，立刻生效 | 开关的价值在于即时，不该等重启 |
| 关闭态 | 面板内说明 + 「在设置里开启」 | 快捷键仍然响应，用户不会以为功能坏了 |
| 构建时机 | 后台渐进，边建边搜 | 不拖慢启动，大工作区也能立刻用 |
| MD 来源 | prerender 的消毒 HTML | 与预览一致；复用同一套指纹与渲染器 ID |
| 接口 | 新增 `GET /api/fulltext`，旧接口不动 | 旧 catalog / server / e2e 测试全都不受影响 |
| 上限 | 单文件 4 MiB、结果 20 文件 × 5 片段、总量 200 MiB，都可配 | 有默认值，也有可调余地 |

## 架构

新增一个包 `internal/fulltext`（四个文件），改动三个既有包。

| 单元 | 做什么 | 依赖 |
|---|---|---|
| `internal/fulltext/extract.go` | HTML → 可见文本行 | `golang.org/x/net/html` |
| `internal/fulltext/tokenize.go` | 文本与查询 → 词项；短语切分 | 无 |
| `internal/fulltext/index.go` | 文档表、倒排表、增删改、查询、片段、分片读写 | 上面两个 |
| `internal/fulltext/service.go` | 事件订阅、防抖、worker、进度、配置热切换 | `catalog`、`prerender` |
| `internal/config` | 三个新键、校验、默认值 | — |
| `internal/server` | `GET /api/fulltext`、`/api/meta` 暴露开关状态 | `fulltext` |
| `internal/cli/serve.go` | 装配 service，watcher 回调转发事件 | 全部 |

数据流：

```
启动 ──> config.Load ──> fulltext.NewService(Settings)
                            │ 开启时：读分片 → 重建倒排表 → 后台 reconcile
                            ▼
watcher ──> catalog.Event ──┬──> hub.Publish (SSE)
                            ├──> prerender.HandleEvents
                            └──> fulltext.HandleEvents（250ms 防抖）

浏览器 ──> GET /api/fulltext?q= ──> index.Query（纯内存）
```

## 配置

三个新键写进 `.mino/config.toml`，都在设置页「工作区」分类下，都**立刻生效**。

| 键 | 类型 | 默认值 | 说明 |
|---|---|---|---|
| `fulltext_index` | 布尔 | `false` | 打开全文索引。关闭时删除 `.mino/index/fulltext/` |
| `fulltext_max_file_bytes` | 整数 | `4194304`（4 MiB） | 单个文件参与索引的最大字节数，超出只索引前面这段 |
| `fulltext_max_total_bytes` | 整数 | `209715200`（200 MiB） | 提取文本的累计上限，到达后不再新增文件 |

校验：
- `fulltext_max_file_bytes` 允许 `65536`（64 KiB）到 `268435456`（256 MiB），越界返回 400，提示「单文件索引上限须为 65536 到 268435456 的整数」。
- `fulltext_max_total_bytes` 允许 `1048576`（1 MiB）到 `4294967296`（4 GiB），越界返回 400，提示「索引总量上限须为 1048576 到 4294967296 的整数」。
- 两个数字都在 `fulltext_index` 关闭时也保存，下次开启直接生效。

`fulltext_max_file_bytes` 不小于 `fulltext_max_total_bytes` 不做校验：总量上限天然更低时以总量为准，这不算错误配置。

`GET` / `PATCH /api/config` 的 JSON 字段名沿用现有 `previewWidth` 的驼峰风格：

| TOML 键 | JSON 字段 |
|---|---|
| `fulltext_index` | `fulltextIndex` |
| `fulltext_max_file_bytes` | `fulltextMaxFileBytes` |
| `fulltext_max_total_bytes` | `fulltextMaxTotalBytes` |

`PATCH /api/config` 处理流程保持现有形状：先 `config.Apply` 写盘，再让 server 用新配置调用 `fulltext.Service.Configure`。写盘失败时不改运行时状态。

`config.Patch` 加三个 `*bool` / `*int64` 字段，与现有 `*string` / `*int` 同构。「没有要保存的字段」这条判断要把三个新字段也算进去。

## 文本提取

`extract.go` 只暴露一个函数：

```go
// Extract 把 HTML 解析成可见文本行。script/style/noscript/template/svg/head 子树跳过，
// <br> 与块级元素边界断行，连续空白合并，空行丢弃。
func Extract(src []byte) []string
```

细节：
- 用 `golang.org/x/net/html` 的 `html.Parse`（它已经是 `prerender` 的间接依赖，`go.mod` 里只有 `golang.org/x/net v0.26.0`，这一版把它从间接依赖提升为直接依赖）。
- 跳过整棵子树的标签：`script`、`style`、`noscript`、`template`、`svg`、`head`、`iframe`（其兜底文本在现代浏览器不渲染）。
- 断行标签：`br`、`p`、`div`、`li`、`tr`、`td`、`th`、`table`、`ul`、`ol`、`dl`、`dt`、`dd`、`pre`、`blockquote`、`h1`–`h6`、`section`、`article`、`header`、`footer`、`nav`、`aside`、`main`、`figure`、`figcaption`、`hr`、`address`、`caption`、`details`、`dialog`、`fieldset`、`hgroup`、`legend`、`menu`、`option`、`output`、`select`、`summary`、`textarea`。
  这串标签的取舍标准只有一条：不同块里的文字绝不能粘成一行，否则短语检索会在块边界上产生虚假命中。`details`/`summary` 尤其重要，因为 Markdown 走 `html.WithUnsafe()` 且消毒策略放行这两个标签，真实文档里会出现。
- 文本节点里的 `\u00a0` 视作普通空格；连续空白（含换行、制表）合并成一个空格；结果行首尾去空白。
- HTML 实体由 `x/net/html` 解码，不需要手动处理 `&amp;` 之类。
- `x/net/html` 的解析器是容错的：畸形标签与非法字节都会得到一棵尽力而为的树，文本仍能取回。因此不做"解析失败"分支，也不写第二套剥标签逻辑；万一将来从 reader 读入时出错，返回空行而不是 panic。

`<pre>` 内部的换行**保留**（代码块按行切），其它块内部的换行合并。

## 分词

`tokenize.go` 有三个入口，共用同一个扫描器。

```go
// Terms 把一段文本切成索引词项。拉丁字母数字连续串 → 小写词项；
// CJK 连续串 → 长度 1 时单字，长度 ≥2 时全部相邻二元组。
func Terms(text string) []string

// Positions 返回每个词项在文本中的起始 rune 偏移，用于短语连续性与片段高亮。
// 同一个词项可能出现多次，全部给出。
func Positions(text string) map[string][]int

// Query 把查询串切成若干"必须全部命中"的组。每组是一串相邻词项，
// 组内词项需要在原文里连续出现（短语）；单个词也是一组，长度 1。
func Query(q string) [][]string
```

规则：
- 一个"词字符"是 Unicode 字母或数字（`unicode.IsLetter || unicode.IsDigit`）。其它字符都是分隔符。下划线与连字符是分隔符，所以 `preview_width` 切成 `preview`、`width`。
- 拉丁词项转小写。不做词干化（stemming），不做停用词。
- CJK 判定：`unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)`。连续的 CJK 与其它字符交替的文本（如 `搜索HTML`）按各自的连续段分别切。
- 索引侧 CJK 用 bigram（相邻两字一组）；查询侧同样切 bigram，所以查询与索引的词项空间一致。
- 相邻二元组的位置相差 1，非相邻的相同二元组（如 `全文全文` 的两个 `全文`）位置相差 2，短语校验靠这个差值判断连续。
- `Query` 里的短语：`"..."` 包起来的部分作为一个整组，组内按上面的规则切词；未加引号的部分按空白分词，每个词各成一组（长度 1）。
- 只有 ASCII 双引号 `"` 被当作短语定界符。没有配对的引号按分隔符处理，其后文本照常分词，不报错。
- 空查询返回空切片。

`Terms` 用于建倒排表（按行统计词频）；`Positions` 在查询阶段对候选行调用，用来校验短语连续性和算出高亮区间。两者共用同一个扫描器，保证词项一致。

bigram 的必然代价：搜 `文搜` 会命中 `全文搜索`，因为两者的二元组完全相同，原文里也确实是连续的两个字。短语校验挡不住这种情况——它本来就是"连续出现"。这是无词典方案的已知召回特性：不加引号的中文短查询会比预期宽一点。写在文档里，不做额外补救（补救只能是引入词典或逐字扫描全文，前者加依赖，后者丢掉索引的意义）。

## 索引

`index.go` 维护两张表，全部在内存，只在构建与关闭时读写磁盘。

```go
type doc struct {
    rel       string
    sha       string          // 源文件内容的 sha256；.md 是 .md 原文的哈希
    renderer  string          // .md 的 prerender 渲染器 ID；HTML 为空
    truncated bool            // 源文件超过单文件上限
    lines     []string        // 提取后的可见文本行
    terms     map[string]int32 // 词项 → 出现次数
    bytes     int             // 提取文本的 UTF-8 字节数
}
```

倒排表是 `map[string][]ref`，`ref` 是 `{doc int32, count int32}`。文档用 `int32` 序号而不是路径，避免每条倒排记录都存字符串。

**单文件上限**：
- HTML：源文件大于 `fulltext_max_file_bytes` 时只读前 N 字节。为保证标签结构尽量完整，截断点回退到最近的 `<` 之前（最多回退 8 KiB）。
- Markdown：上限作用于**渲染后的 HTML**。`.md` 全文读入用于算 `sha`（`prerender` 自身有 16 MiB 的源文件上限，超过时 `pre.HTML` 返回 `ErrRender`，该文件被跳过）。拿到消毒 HTML 后若超过 `fulltext_max_file_bytes`，在标签边界截断再 `Extract`。
- 两种情况都置 `truncated = true`。

**总量上限**：条目新增或重建在写锁内完成，同时维护累计 `bytes`（提取文本的 UTF-8 字节数）。
- 新增：若累加后超过 `fulltext_max_total_bytes`，不新建条目，把路径记进 `skipped`，置 `capped = true`。
- 重建：先减去旧条目的 `bytes`，再加上新的。仍然超限时恢复旧条目并把路径记进 `skipped`，避免一次编辑把已有结果删掉。
- `skipped` 的路径在每次重建时都会再试一次（文件可能已经变小），所以上限调大后无需特殊处理就能自动补上。

**匹配与排序**：
1. 取所有组的词项并集，按倒排表求交，得到候选文档集合。
2. 对每个候选文档逐行扫描：用 `Positions` 判断该行是否满足每一组（组内词项按位置差 1 连续出现），满足即记为命中行。扫描同时记录命中区间。
3. 文件得分 = 命中行数 × 3 + 命中次数合计 + 路径命中加成（查询任一词项出现在路径里时 +5）。按得分降序，同分按路径字典序。

第 2 步的逐行扫描只发生在候选文档上，而候选取自倒排表求交，规模很小。不做位置倒排表（那会把索引体积放大数倍），换来的是实现简单、片段与高亮一次扫描同时得到。

**片段**：每个文件最多 5 条。取命中行里命中次数最多的 5 行（同分取靠前的行），按首个命中位置截取前后各 40 个字符（不足时贴边），两端加省略号。`ranges` 是片段字符串内所有命中词项的 `[start,end)` 区间（UTF-16 码元），按 start 排序并合并重叠。多词 AND 时同一行的所有命中词项都进 `ranges`。

**落盘**：`.mino/index/fulltext/<k[:2]>/<k>.json`，其中 `k = sha256(rel)` 的十六进制。内容：

```json
{
  "version": 1,
  "rel": "docs/sample.md",
  "sha": "…",
  "renderer": "markdown-gfm-v3",
  "truncated": false,
  "lines": ["…"]
}
```

- 文件名与目录都用 `rel` 的哈希：避免路径里的 `/` 建出深目录，也让分片数在工作区规模下均匀分布。
- 写入走临时文件加 `rename`，与 `prerender.Cache` 同样方式。
- `rel` 存在 JSON 里，用于反查与孤儿清理。
- 启动读分片时，`version` 或字段缺失的整片删除。
- 关闭索引时删除整个 `.mino/index/fulltext/`。
- 删除文件、或文件不再被 catalog 收录时，删对应分片。

**新鲜度判定**：条目里的 `sha` 与当前源文件 `sha256` 相同、且 `.md` 的 `renderer` 等于 prerender 当前渲染器 ID 时视为新鲜。任一不同就重建。这里比较内容哈希而不是 mtime/size，理由与 `prerender.Fresh` 相同：粗粒度文件系统时钟下的同尺寸编辑会被漏掉。

`prerender.Service` 目前不对外暴露渲染器 ID（`reg` 是私有字段）。为此加一个小方法：

```go
// RendererID 返回 rel 对应渲染器的 ID，没有渲染器时返回空串。
func (s *Service) RendererID(rel string) string
```

`fulltext` 用它判断 `.md` 条目是否因渲染器升级而失效。

## 服务

`service.go` 的职责是"什么时候重建"，以及对外暴露状态。

```go
type Service struct{ … }

// Settings 是 service 需要的全部运行时配置，不让 fulltext 依赖 internal/config。
type Settings struct {
    Enabled       bool
    MaxFileBytes  int64
    MaxTotalBytes int64
}

func NewService(root string, cat *catalog.Catalog, pre *prerender.Service, s Settings) *Service
func (s *Service) Configure(next Settings)   // 开/关、上限变化
func (s *Service) HandleEvents(evs []catalog.Event)
func (s *Service) Query(q string) Result
func (s *Service) Close()

// Result 是 Query 的返回值，也是 /api/fulltext 的响应体。
type Result struct {
    Enabled  bool
    Building bool
    Indexed  int
    Total    int
    Capped   bool
    Files    []FileResult
}

type FileResult struct {
    Path      string
    Matches   int      // 命中行数
    Truncated bool
    Snippets  []Snippet
}

type Snippet struct {
    Text   string
    Ranges [][2]int // UTF-16 码元偏移
}
```

`NewService` 不启动任何东西；`serve.go` 拿到实例后立刻调一次 `Configure(settings)`，服务端与测试都走同一个入口，不存在"没 Configure 就能搜"的状态。

`internal/config` 只负责读写与校验这三个键；`internal/cli/serve.go` 与 `internal/server` 把 `config.Config` 翻译成 `fulltext.Settings`。这样 fulltext 不认识 config 包，也不会跟着配置结构一起变。

**Configure**：
- `Enabled` 由 `false` 变 `true`：读分片，逐条比对新鲜度，新鲜的直接装进内存；不新鲜的进重建队列；再补上 catalog 里所有"没有分片"的路径。整个过程在后台 goroutine 里跑，`Configure` 立即返回。装进内存的条目立刻可搜，队列里的路径按完成顺序逐条可搜。
- 由 `true` 变 `false`：停 worker、等在建的条目落地、删 `.mino/index/fulltext/`、清空内存。
- `Enabled` 保持 `true` 但上限变小：只更新 `Settings`，不主动重建；下一次重建按新上限执行。上限变大时对之前跳过的路径补一次重建。
- 先关后开（同一次会话里切换两次）：第二次 `Configure` 等价于一次全新的开启，重新读分片。由于关闭时目录已被删，实际效果是全量重建。

**HandleEvents**：
- `removed`：立刻从内存删条目并删分片，同步执行（很便宜）。
- `added` / `changed`：路径进防抖集合。250ms 内没有新事件才把整批路径交给 worker。同一路径在防抖窗口里重复出现只算一次。
- 事件在索引关闭时全部忽略。

**worker**：固定 2 个（与 `prerender` 一致）。一条路径的重建流程：

1. `catalog.Has(rel)` 为假 → 删条目，返回。
2. `catalog.IsHTML(rel)` → 读文件（按上限截断）→ `Extract` → 建条目。
3. `catalog.IsMarkdown(rel)` → 先读 `.md` 原文算 `sha`。与现有条目相同则跳过。不同则调 `pre.HTML(rel)` 拿消毒 HTML（`prerender` 内部有自己的缓存与新鲜度检查，必要时同步渲染）→ `Extract` → 建条目，`renderer` 记为渲染器 ID。
4. `pre.HTML` 返回 `ErrNotFound` 时按第 1 步处理（文件在 catalog 里但读不到，说明刚被删）。
5. `pre.HTML` 返回 `ErrRender` 时记一条 stderr 日志，跳过该文件，不阻塞队列。

**进度**：`Indexed` 是当前内存里的条目数，`Total` 是 catalog 里 HTML + Markdown 的路径总数（索引关闭时为 0），`Capped` 是总量上限是否触发。三者都通过 `Query("")` 读到；`/api/meta` 只额外暴露开关状态。

**watcher 起不来时**：`serve.go` 里 `watcher.Start` 失败只关掉 watch，服务照常跑（现有行为，UI 显示"Live reload unavailable"）。此时索引会在 `Configure` 里全量构建一次，但之后不再跟随磁盘变化。这是已知降级：面板的 `building` 会停在 `false`、`indexed` 等于 `total`，搜索结果反映的是启动那一刻的内容。文档里写明这一条。

**Close**：停接受新任务、丢弃未到期的防抖批次、等在跑的 worker 退出、刷一次盘，返回。

**并发**：`index` 用一个 `sync.RWMutex`，`Query` 持读锁，条目的增删改持写锁。单次查询是纯内存遍历，持锁时间与文档数线性相关但在 20 个结果的规模下可以忽略，不做快照复制。`Service.Close` 之后 `HandleEvents` 与 `Query` 都变成空操作，不 panic：`serve.go` 里 `fulltext.Close` 排在 watcher 关闭之后调用。

## 接口

新增一条工作台根路由，与 `/api/tree`、`/api/search` 同级，不进 `/api/dev`。

```
GET /api/fulltext?q=<query>
```

响应始终是 200 JSON。

索引关闭：

```json
{ "enabled": false, "building": false, "indexed": 0, "total": 0, "capped": false, "results": [] }
```

索引开启、构建中：

```json
{
  "enabled": true,
  "building": true,
  "indexed": 12,
  "total": 30,
  "capped": false,
  "results": []
}
```

有结果（查询 `全文 搜索`）：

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
      "snippets": [
        {
          "text": "…全文搜索支持预先扫描建立索引…",
          "ranges": [[1, 3], [3, 5]]
        }
      ]
    }
  ]
}
```

规则：
- `q` 为空或全是空白：`results` 为空数组，其余状态字段照常返回。
- `matches` 是命中行数。
- `snippets` 最多 5 条。窗口锚定在该行**第一个**命中处，前后各 40 个字符（不足时贴边），两端加省略号，所以单条 `text` 不超过 82 个字符加上两个省略号；同一行更远处的命中不进入这一条片段。
- `results` 最多 20 个文件。
- `ranges` 是 `text` 内的 `[start, end)` 偏移，单位是 **UTF-16 码元**，与 JavaScript 字符串下标一致，前端可以直接 `text.slice(start, end)`。Go 侧用 `unicode/utf16` 把 rune 偏移换算成码元偏移；BMP 之外的字符（emoji 等）算 2 个码元。测试覆盖含 emoji 与中文的片段。
- 请求带 `q` 但索引关闭时，仍是 `enabled: false` 与空结果，不报错。
- 接口只读内存，不读磁盘，不做同步构建。

`/api/meta` 增加一个字段，让首屏就能决定活动栏搜索入口的开关状态：

```json
{ "name": "…", "watchEnabled": true, "fulltext": true }
```

`fulltext` 表示索引当前是否开启。构建进度仍然只从 `/api/fulltext` 读，`/api/meta` 保持轻量。

## 前端

### 视图与快捷键

`WorkbenchApp` 的 `sidebarView` 从 `"explorer" | "settings"` 扩为 `"explorer" | "search" | "settings"`。

活动栏顺序：Explorer、搜索、设置（设置仍在底部，用 `mt-auto`）。搜索按钮复用现有 `search` 图标，可访问名称 `搜索`，`title="搜索（Ctrl+Shift+F）"`，同样带 `aria-controls="sidebar"` 与 `aria-expanded`。

- 点搜索按钮：`sidebarView` 不是 search 时切过去并展开；已是 search 且展开时折叠；已是 search 但折叠时展开。
- 折叠搜索视图后，按 `Ctrl/Cmd+Shift+F` 重新展开，选中项保持 search，输入框自动聚焦并全选。
- 从搜索切到 Explorer 或设置时，搜索框内容与结果保留在组件状态里（组件保持挂载，用 `hidden` + `inert` 隐藏），不清空，也不重新查询。

侧栏宽度：搜索视图用与 Explorer 相同的 `min(var(--mino-sidebar-width), 32vw)`。

### 快捷键处理

`isSearchHotkey(event)` 放在 `web/src/features/search/SearchPane.tsx` 导出，规则：

```ts
// Ctrl/Cmd + Shift + F，且不按 Alt。key 比较用 toLowerCase()。
```

在 `WorkbenchApp` 里用与 Quick Open 相同的 `document` 捕获阶段监听。命中时 `preventDefault()`：
- 搜索视图未展开，或当前是别的视图：切到搜索并展开，输入框聚焦、全选。
- 搜索视图已展开且焦点在输入框：折叠视图，焦点转到活动栏搜索按钮。

Quick Open 打开时不抢：若 `quickOpenOpen` 为真，本次按键交给 Quick Open（它自己只认 `Ctrl/Cmd+P` / `E`，所以实际效果仍是打开搜索面板）。为免歧义，实现时先判断搜索快捷键，命中就直接处理并 `return`，无论 Quick Open 是否打开。

预览 iframe 内的快捷键沿用现有机制：`PreviewPane` 已有 `bindPreviewHotkeys` 在 iframe 同源文档上挂 `keydown`，给它加一个 `onSearchHotkey` 回调，与 `onQuickOpenHotkey` 并列。这样在预览 HTML 里按 `Ctrl+Shift+F` 也能打开搜索。

注意与浏览器自带的 `Ctrl+Shift+F`（全文查找）冲突：`preventDefault` 之后浏览器不再弹自己的查找框。这是预期行为。Firefox 上 `Ctrl+Shift+F` 也可能是别的功能，但同样被 `preventDefault` 拦下；`Cmd+Shift+F` 在 macOS 上默认没有浏览器占用。

### 搜索面板

新组件 `web/src/features/search/SearchPane.tsx`，props：

```ts
type SearchPaneProps = {
  enabled: boolean;
  onEnable: () => void;       // 跳设置 > 工作区并聚焦开关
  onOpenPath: (path: string) => void;
  focusToken: number;         // 每次展开 +1，用于聚焦输入框
};
```

结构自上而下：

1. **输入行**：`type="search"` 输入框，占满宽度，高 `h-settings`（30px）。左侧放大镜图标，右侧（有内容时）一个清除按钮。`placeholder="在工作区里搜索"`。
2. **状态行**：`text-caption text-muted`，高 `h-header`。文案由 `formatResultSummary(res, query)` 生成，规则是拼一段而不是单选：
   - 进度段：`building` 为真时是 `已索引 12/30`，否则为空。
   - 结果段：有查询且 `results` 非空时 `N 个文件，M 处匹配`；有查询但为空时 `没有匹配的内容`；无查询且已建完时 `共 30 个文件`；无查询且在建时为空。
   - `capped` 为真时在末尾追加 ` · 索引已达上限`。
   - 两段都有时用 ` · ` 连接，例如 `已索引 12/30 · 3 个文件，9 处匹配`。
   - 请求失败时整行换成 `搜索失败，请重试`（由组件判断，不调用 `formatResultSummary`）。
3. **结果列表**：`overflow-y-auto`，虚拟化不做（上限 20 个文件，最多 100 条片段）。

结果行：

- **文件行**：`h-row-lg`，图标（`fileIconName`）+ 路径（`text-body`，文件名部分不加粗，路径里目录部分用 `text-muted`）+ 右侧匹配数徽标（`text-caption text-muted`）。`aria-expanded` 表示片段是否展开，默认全部展开。点击切换展开 / 收起。`truncated` 文件在路径后追加 ` · 仅索引了一部分`（不写具体字节数，避免前端为了一句文案去读配置）。
- **片段行**：缩进对齐到文件名下方（左内边距与文件图标宽度一致），`text-ui`，单行省略（`truncate`），`title` 为完整片段。命中区间用 `<mark className="rounded-sm bg-match text-inherit">` 包裹，与 Quick Open 的高亮样式一致。点击调用 `onOpenPath(path)`，不关闭搜索视图。

键盘：输入框内 `Enter` 立即查询（跳过防抖），`ArrowDown` 把焦点移到第一个文件行，结果行内 `ArrowDown` / `ArrowUp` 在文件行之间移动、`Enter` 打开当前文件行、`Home` / `End` 到首尾。

**关闭态**（`enabled === false`）：不渲染输入框与结果，只渲染一块居中说明：

- 标题：`全文索引未开启`
- 正文：`开启后，Mino 会在后台为工作区里的 HTML 与 Markdown 建立索引，供这里按内容搜索。`
- 按钮：`在设置里开启`，调用 `onEnable`。

关闭态同样响应 `Ctrl/Cmd+Shift+F`：只展开视图，没有输入框可聚焦，焦点落在说明块本身（`tabIndex={-1}`）。这样"再按一次折叠"的行为在两种状态下一致。

`onEnable` 的行为由 `WorkbenchApp` 提供：调 `showView("settings")`，并请求设置会话切到「工作区」分类、聚焦全文搜索开关。

设置分类目前是 `SettingsSession` 的内部状态，且在设置视图失活时会被重置成 `preview`。为此给 `SettingsSession` 加一个受控入口：

```ts
// SettingsSessionProps 新增
focusRequest?: { category: SettingsCategory; field: string; nonce: number };
```

`active` 变真、或 `focusRequest.nonce` 变化时，会话把分类设为 `request.category`；「工作区」表单里的全文搜索开关挂 `data-field="fulltext-index"`，`SettingsDetail` 在该字段出现后用 `useEffect` 聚焦一次。`WorkbenchApp` 每次点「在设置里开启」都把 `nonce` 加一，所以重复点也能再次聚焦。

### 客户端逻辑

`web/src/lib/fulltext.ts` 放纯函数与类型：

```ts
export type Snippet = { text: string; ranges: [number, number][] };
export type SearchFileResult = { path: string; matches: number; truncated: boolean; snippets: Snippet[] };
export type FulltextResponse = {
  enabled: boolean;
  building: boolean;
  indexed: number;
  total: number;
  capped: boolean;
  results: SearchFileResult[];
};

export function toFulltextResponse(body: unknown): FulltextResponse;
export function splitRanges(text: string, ranges: [number, number][]): { text: string; hit: boolean }[];
export function formatResultSummary(res: FulltextResponse, query: string): string;
```

`splitRanges` 把片段字符串按命中区间切成若干段，供渲染 `<mark>`。区间越界、重叠、逆序都要能安全处理（裁剪到 `[0, text.length]`，重叠合并，忽略空区间）。

`web/src/lib/api.ts` 增加：

```ts
export async function fetchFulltext(q: string, signal?: AbortSignal): Promise<FulltextResponse>;
export async function fetchMeta(signal?: AbortSignal): Promise<WorkspaceMeta>; // 已有，扩展 fulltext 字段
```

`WorkspaceMeta` 加 `fulltext: boolean`。

`SearchPane` 内部：`query` 状态、`250ms` 防抖（`useEffect` + `setTimeout`，组件卸载或 query 变化时清理）、请求序号防止旧响应覆盖新响应（沿用 `WorkbenchApp` 里 `listingRequestId` 的写法）、`AbortController` 取消在途请求。

### 设置页

「工作区」分类末尾新增一块 `全文搜索`，三个字段：

| 标题 | 控件 | 说明 |
|---|---|---|
| 全文搜索 | 开关（标题与开关同行） | 为 HTML 与 Markdown 建立内容索引，供左侧搜索视图使用。保存后立即生效，无需重启。 |
| 单文件上限 | 整数输入（字节） | 超过这个大小的文件只索引前一段。保存后立即生效。 |
| 总量上限 | 整数输入（字节） | 索引文本的累计上限。保存后立即生效。 |

- 与其它工作区字段一样，只有「保存」按钮提交，请求体加三个字段。
- 开关也在保存时才提交。「立刻生效」指的是**保存成功后**不用重启 mino，而不是改动即提交。
- 保存成功后，`WorkbenchApp` 用返回的配置更新 `fulltextEnabled` 状态，`SearchPane` 随即切换关闭态 / 可用态。
- 三个值在本地做与后端一致的校验（整数范围），不合法时不发请求，错误句显示在对应字段说明下，沿用现有字段级错误的写法。
- 「工作区」分类的说明仍标「下次启动」——这三个字段是例外，说明里逐条写「保存后立即生效」。分类说明不改，避免误导其它四个字段。

`docs/config-ui.md` 里「开关」一节现在写的是「现在没有这种配置项，不做出控件」，这次要改成实际规格。

「工作区」分类的说明从「下次启动」改成「保存后生效」。这是唯一一处**既有文案的改动**：四个旧字段仍是重启后生效，但三个新字段是保存后立即生效，一句话无法同时准确描述七个字段。改法是把分类说明写成「保存后生效」，四个旧字段各自的说明后面补一句「重启 mino 后生效」，新字段补「保存后立即生效」。

同理，`SettingsSession` 的 `IDLE` 状态句目前是「重启 mino 后生效。这次若用了 --port，正在听的端口以命令行为准。」——它对全文搜索的三个字段不成立。改成两条状态句：

- 只改了旧字段：现有 `IDLE` 原样。
- 改到了全文搜索字段：`已保存。搜索设置立即生效；名称、端口、监听地址与忽略规则在重启 mino 后生效。`

判断"改到了哪些字段"用保存前后与快照的差异，`SettingsSession` 已有草稿与快照的比较逻辑，扩展即可。

## 文档

- 新增 `docs/search.md`：
  - 三个配置键与默认值、生效时机
  - `GET /api/fulltext` 的请求与响应形状，以及 `ranges` 用 UTF-16 码元偏移
  - 提取规则（跳过哪些标签、哪里断行）与分词规则（拉丁按词、CJK bigram、短语）
  - 三个上限的实际含义与超限时的表现
  - bigram 的召回特性：`文搜` 会命中 `全文搜索`
- `docs/config.md` 增加三个键，生效时机写「保存后立即生效」。
- `docs/config-ui.md` 的「开关」一节改为真实规格，并补一句整数输入用于字节上限；同时补上"保存后立即生效"和"重启后生效"两类字段并存时的状态句写法。
- `README.md`：
  - Workbench 一节加搜索视图、`Ctrl/Cmd+Shift+F`、结果粒度、关闭态行为
  - Configuration 示例里补三个键
  - Security 一节补一句：同源预览页可以调用 `/api/fulltext`，读到工作区内任意 HTML/Markdown 的可见正文，暴露面与 `/api/raw/` 同级
  - Limitations 一节补：索引不覆盖 `.js` / `.css` / 附属资源；`.md` 的索引来自 prerender 的 HTML，渲染器升级后会自动重建
- `docs/dev-api.md` 不改（新路由不在 `/api/dev` 下）。
- 新增一条 CLI 文档测试（放在 `internal/cli/docs_test.go`，与现有文档测试同一处），断言 `docs/search.md` 里出现 `GET /api/fulltext`、三个键名与 `ranges`。

## 测试

### Go

`internal/fulltext/extract_test.go`：
- `script` / `style` / 注释 / `svg` 里的文字不出现。
- `p`、`li`、`h2` 边界的文本分成不同行。
- `pre` 内部保留换行，其它块内部合并换行。
- HTML 实体正确解码（`&amp;` → `&`）。
- 非法字节退化为纯文本，不 panic。
- 空文档返回空切片。

`internal/fulltext/tokenize_test.go`：
- `Hello-World_2` → `hello`、`world`、`2`。
- `全文搜索` → `全文`、`文搜`、`搜索`。
- 单字 CJK `搜` → `搜`。
- 混合 `搜索HTML` → `搜索`、`html`。
- `Positions("全文全文")` 里 `全文` 有两个起始位置，差值 2（不连续）。
- `Positions("全文搜索")` 里 `全文` 在 0、`文搜` 在 1（连续）。
- 查询 `foo "bar baz" qux` → 三组：`[foo]`、`[bar, baz]`、`[qux]`。
- 未闭合引号当作普通字符。
- 空查询返回空。

`internal/fulltext/index_test.go`：
- 增 / 改 / 删后 `Query` 结果符合预期。
- 多词 AND：只命中行同时包含全部词项的文件。
- 短语：`"bar baz"` 不命中 `bar xx baz`。
- bigram 召回特性：查 `文搜` 命中 `全文搜索`（记录为已知行为）。
- `ranges` 在含中文与 emoji 的片段里是 UTF-16 码元偏移，切分后拼回原文。
- 单文件超限时 `truncated` 为真，且只索引截断部分。
- 总量超限后 `capped` 为真，新文件进 `skipped`，已有文件的重建仍成功。
- 分片写入后重新加载，条目内容一致；版本不符的分片被删除。
- 20 个文件 / 5 条片段的上限生效。

`internal/fulltext/service_test.go`：
- `Configure` 打开后，catalog 里的文件陆续出现在 `Indexed` 里，`Total` 等于 HTML + Markdown 数量。
- 关闭后内存清空、目录删除。
- 同一路径在防抖窗口里多次变更只重建一次（用可注入的渲染计数验证）。
- `.md` 的 `sha` 未变时不调用 `pre.HTML`。
- `.md` 的 `renderer` 变化时（换一个注册表）重建。
- `removed` 事件同步删条目。
- `Close` 之后再 `HandleEvents` 与 `Query` 不 panic。
- 索引关闭时 `/api/fulltext` 的 `Total` 为 0，而不是 catalog 的文件数。

`internal/catalog`：不改。

`internal/config/config_test.go`：
- 三个键的默认值。
- 越界值返回 400 与对应提示句。
- `PATCH` 只带 `fulltextIndex` 时其它键不变。
- 配置文件缺失时写出的默认 `config.toml` 含三个键。

`internal/server/server_test.go`：
- 索引关闭时 `GET /api/fulltext?q=x` 返回 `enabled: false` 与空 `results`。
- 构建中返回 `building: true` 与进度数字。
- 有结果时形状正确，`ranges` 非空。
- `q` 为空时 `results` 是空数组而不是 `null`。
- `/api/meta` 带 `fulltext` 字段。

`internal/integration/e2e_test.go`：
- 开启索引后，`GET /api/fulltext?q=` 能搜到 `example/docs/sample.md` 里的中文短语。
- 修改 `sample.md`、等防抖后，新内容可搜、旧内容搜不到。

### Vitest

`web/src/lib/fulltext.test.ts`：
- `toFulltextResponse` 对缺字段、错类型给出安全默认值。
- `splitRanges` 处理正常、越界、重叠、逆序、空区间。
- `formatResultSummary` 在 building、capped、无查询、无结果、有结果、进度与结果并存六种情况下的文案。

`web/src/features/search/SearchPane.test.tsx`：
- 关闭态只显示说明与按钮，点按钮触发 `onEnable`。
- 输入后 250ms 才发请求；快速连续输入只发最后一次。
- 旧响应晚到不覆盖新结果。
- `Enter` 立即查询。
- 文件行点击切换展开；片段点击调用 `onOpenPath`。
- 高亮区间渲染成 `<mark>`。
- 请求失败时状态行是 `搜索失败，请重试`。

`web/src/app/WorkbenchApp.search.test.tsx`：
- 活动栏有三个按钮，顺序是 Explorer、搜索、设置。
- `Ctrl+Shift+F` 展开搜索视图并聚焦输入框；再按折叠并聚焦活动栏搜索按钮。
- 从搜索切到设置再切回，输入框内容与结果都保留。
- 关闭索引时面板显示跳转按钮，点了进入设置 > 工作区且开关获得焦点。
- 保存开启索引后，面板从关闭态变成可用态。

`web/src/app/WorkbenchApp.settings.test.tsx`：现有断言活动栏按钮为 2 个的用例改成 3 个，其余不动。

`web/src/features/settings/SettingsSession.test.tsx`：
- 「工作区」分类的说明改为「保存后生效」，其余两项不变。
- 只改全文搜索字段时，保存后的状态句是新的那条；只改名称时仍是原来的 `已保存。重启 mino 后生效。`。
- 全文搜索开关、两个上限字段在保存中同样禁用。
- 两个上限的本地校验错误句与后端一致。

`web/src/styles/no-raw-color.test.ts` 等现有样式约束测试保持通过：新增样式只用已有 token。

## 已知风险

1. **内存**：总量上限 200 MiB 意味着最坏情况下索引常驻约 200 MiB 文本加倒排表。默认值可在设置里调低；文档里写明这一点。
2. **bigram 召回偏宽**：不加引号的中文查询会命中"包含这两个字"的页面。靠片段展示让人自己判断，不做额外补救。
3. **MD 一致性依赖 prerender**：索引取的是 prerender 的输出。渲染器 ID 变化时自动全量重建，但重建期间旧条目仍在内存里，会有短暂的"旧文本可搜、新文本搜不到"窗口。
4. **`.mino` 体积**：索引与 prerender 缓存各存一份文本。关闭索引会删索引目录；开启状态下两者并存。
5. **首屏无法判断索引规模**：`/api/meta` 只带开关状态，进度要打开搜索视图才拉。若面板打开时构建已接近完成，用户看到的是跳变的数字，而不是从头增长。
6. **watcher 失效后的静默陈旧**：watcher 起不来时索引只在启动时构建一次，之后磁盘变化不再反映到搜索结果里，而 UI 除了已有的"Live reload unavailable"横幅没有额外提示。

## 实现顺序

供后续 plan 参考，本次不写。

1. `extract` 与 `tokenize`（纯函数，测试先行）
2. `index`（内存表 + 分片读写）
3. `config` 三个键
4. `service`（防抖、worker、Configure）
5. `server` 路由与 `/api/meta` 字段
6. `cli/serve.go` 装配
7. 前端 `lib/fulltext.ts`、`SearchPane`、活动栏与快捷键
8. 设置页三个字段
9. 文档与文档测试
