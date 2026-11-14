# 单页 HTML 的标准大模型接口

**Date:** 2026-11-14
**Status:** Pending spec review
**Scope:** 设置页维护一套模型连接，后端按该连接的协议和默认模型提供统一的流式对话接口，供工作区里的单页 HTML 调用。

## Problem

工作区里的单页 HTML 与工作台同源，可以调用 `/api/*`，但今天没有调用大模型的途径。页面若自己保存上游地址和密钥，密钥会留在页面里，协议差异也会进到每一个 HTML 文件。

## Goals

1. 设置里可以维护一套连接：显示名、API 地址、协议、API 密钥，以及若干条模型（ID 和显示名），并指定其中一条为默认。
2. 协议第一版支持 OpenAI Chat Completions 和 Anthropic Messages。
3. `POST /api/dev/llm/chat` 只接受多轮 `messages`，流式返回助手可见文本。调用方不传模型。后端使用已保存的默认模型。
4. 页面可以用 `/api/dev/resource/sdk/llm.js` 里的 `Mino.chat(messages, onText)` 完成这次调用。
5. 密钥只留在服务端。设置接口和现有的 `GET /api/config` 都不返回密钥。
6. 保存后，下一次对话即使用新配置，不必重启 mino。

## Non-Goals

- 页面指定模型，或一次请求覆盖默认模型
- 多个供应商
- OpenAI Responses、Gemini
- 工具调用、图片输入、embeddings
- 由调用方设置温度或 `max_tokens`
- 从上游拉取模型列表
- 把已保存的密钥读回页面
- 工作台里的聊天窗
- 改变 `GET` / `PATCH /api/config` 的形状
- 为这套接口增加登录或单独的来源校验。现有的 Host 检查仍然包住全部路由
- 把已有的工作台接口改到 `/api/dev`。`/api/config`、`/api/tree`、`/api/search`、`/api/meta`、`/api/events`、`/api/raw/`、`/api/html/` 保持原路径

## Approach

页面只提交 Mino 自己的 `messages`。对话网关读出已保存的协议、密钥和默认模型 ID，交给对应适配器翻译成上游请求，再把上游的流收成同一种文本片段。短脚本只包这一次 HTTP 调用。

六块各自只有一个职责：

| 单元 | 做什么 | 依赖 |
|---|---|---|
| 模型配置 | 读写这一套连接。读接口只报告密钥是否已填写 | `.mino/llm.toml` 与 `.mino/llm-key` |
| 对话网关 | 校验消息，取配置快照，调用适配器，写出统一的流 | 模型配置、两个适配器 |
| OpenAI 适配器 | 翻译 Chat Completions 请求并解析其 SSE | 上游 HTTP |
| Anthropic 适配器 | 翻译 Messages 请求并解析其 SSE | 上游 HTTP |
| `POST /api/dev/llm/chat` | HTTP 入口 | 对话网关 |
| 短脚本与「模型」设置页 | 浏览器里的调用方式，以及编辑这一套连接 | 上面的 HTTP |

配置存放和校验放在独立的模型配置包里。适配器与网关放在 `internal/llm`。HTTP 路由仍写在 `internal/server`，与现有的 `/api/config` 一样。设置页沿用现有的分类会话。

一次调用的路径是：单页 HTML → `Mino.chat` → `POST /api/dev/llm/chat` → 读出连接与默认模型 → 对应适配器 → 上游流 → 统一文本片段 → `onText`。

## 路径约定

`/api/dev/` 下面分两类，互不混放。

**能力接口**放在 `/api/dev/<能力>/`。一项能力的调用和设置读写都在它自己的这一段里。大模型是第一项能力：

| 方法与路径 | 谁调用 | 作用 |
|---|---|---|
| `POST /api/dev/llm/chat` | 工作区 HTML | 流式对话 |
| `GET /api/dev/llm/settings` | 设置页 | 读取连接，不返回密钥 |
| `PUT /api/dev/llm/settings` | 设置页 | 保存连接 |

**给前端用的标准库**放在 `/api/dev/resource/<分类>/`。分类是这一层目录名。本版只有一类：`sdk`，放开发用的 JS 脚本。每个脚本一个文件，文件名是它所属的能力或工具名。大模型的脚本是 `GET /api/dev/resource/sdk/llm.js`。短脚本内部请求 `POST /api/dev/llm/chat`。

以后新增能力接口仍用 `/api/dev/<能力>/`，不挂到 `/api/` 根上，也不把脚本放进能力目录。以后新增标准库仍放在 `/api/dev/resource/<分类>/` 下；新的分类先写进 `docs/dev-api.md` 再实现。本版不新增 `sdk` 以外的分类。

实现时把这两段约定写进 `docs/dev-api.md`，并列出已经存在的路径。新增或改动这些路径时先改 `docs/dev-api.md`。

## 模型配置

`.mino/` 不会被目录或 `/apps/` 提供出去。模型配置与 `config.toml` 分开。

`.mino/llm.toml` 只放非密钥字段：

```toml
display_name = "DeepSeek"
base_url = "https://api.deepseek.com/v1"
protocol = "openai-completions"
default_model = "deepseek-chat"

[[models]]
id = "deepseek-chat"
name = "DeepSeek Chat"
```

- `display_name`：去掉首尾空白后不能为空。
- `base_url`：去掉首尾空白和末尾斜杠后，必须是带主机的 `http` 或 `https` 绝对地址。OpenAI 兼容填到版本前缀为止，例如 `https://api.deepseek.com/v1`。Anthropic 填源站根，例如 `https://api.anthropic.com`。
- `protocol`：`openai-completions` 或 `anthropic-messages`。
- `models`：有序列表，保存时保持提交顺序。每条有 `id` 和 `name`。`id` 去掉首尾空白后不能为空，且不能含空白，同一列表里不能重复。`name` 去掉首尾空白后不能为空，可以含空格。写入文件的是去掉首尾空白后的值。
- `default_model`：默认模型的 `id`。列表至少有一条时，它必须等于其中一条的 `id`。列表为空时，它必须为空。

密钥写在 `.mino/llm-key`。文件内容是去掉首尾空白后的密钥，不加额外换行。权限为 `0600`；保存时若文件已存在，也把权限收到 `0600`。该文件不进 `llm.toml`。`apiKey` 为 JSON `null` 时删除这个文件。密钥视为已填写，当且仅当文件存在且去掉首尾空白后非空。

两个文件都不存在时，读取结果是空连接：显示名和地址为空，协议为 `openai-completions`，模型列表为空数组，默认模型为空，密钥为未填写。校验失败不创建文件。第一次成功保存才创建。

读写与对话开始时的快照共用一把锁。快照包含地址、协议、密钥、默认模型 ID 和模型列表。放出锁之后再访问上游。进行中的回复继续用这次快照。下一次对话使用保存后的值。

### 设置接口

`GET /api/dev/llm/settings` 与成功的 `PUT /api/dev/llm/settings` 返回同一 JSON 形状，`Content-Type` 为 `application/json`。响应用空数组而不是 `null` 表示没有模型。响应里没有 `apiKey`。

```json
{
  "displayName": "",
  "baseUrl": "",
  "protocol": "openai-completions",
  "keyConfigured": false,
  "defaultModel": "",
  "models": []
}
```

`PUT` 使用严格 JSON：未知字段、类型不对，返回 400，`请求无效`。它整份替换非密钥字段。`apiKey` 有三种写法：

- 请求里没有 `apiKey`：保留原密钥。只含空白的字符串同样视为没有写密钥。
- 非空字符串：去掉首尾空白后替换密钥。
- JSON `null`：删除密钥。

保存只做本地校验，不向上游发请求。`PUT` 的第一处失败即返回：

| 条件 | 状态码 | `error` |
|---|---|---|
| JSON 不合法、类型不对或含未知字段 | 400 | 请求无效 |
| 显示名为空 | 400 | 显示名不能为空 |
| 地址不是合法的 `http`/`https` 绝对地址 | 400 | API 地址无效 |
| 协议不是两个值之一 | 400 | 协议无效 |
| 模型 ID 为空或含空白 | 400 | 模型 ID 无效 |
| 模型名称为空 | 400 | 模型名称不能为空 |
| 模型 ID 重复 | 400 | 模型 ID 不能重复 |
| 有模型但默认 ID 不在列表中，或没有模型却带了默认 ID | 400 | 默认模型无效 |
| 文件读不出来或 TOML 无法解析 | 500 | 无法读取模型配置 |
| 写入失败 | 500 | 无法写入配置 |

模型行按顺序检查 ID，再检查名称；全部行都合法后再检查重复，然后检查默认模型。

对话使用同一套结构校验。显示名不参与对话。地址为空、密钥未填写、默认模型为空时，对话使用下一节的「尚未填写」句子，而不使用本表的「无效」句子。

## 标准对话接口

`POST /api/dev/llm/chat` 的请求体只有 `messages`。先按原始 JSON 对象检查，再交给网关。请求体超过 1 MiB 时返回 400，`请求无效`。含 `model` 时优先返回 400，`不能指定模型`。根对象还有其他未知字段、JSON 不合法或根类型不对时，返回 400，`请求无效`。

`messages` 缺失、不是数组或为空数组时，返回 400，`messages 不能为空`。每条必须是对象，且只能有 `role` 和 `content`；否则返回 400，`请求无效`。`role` 缺失或不是 `system`、`user`、`assistant` 时，返回 400，`消息角色无效`。`content` 缺失或不是字符串时，返回 400，`消息内容必须是字符串`。`content` 可以是空字符串。没有 `role` 为 `user` 的消息时，返回 400，`至少要有一条 user 消息`。按此顺序检查，请求不合法时不会被配置错误盖住。

然后取配置快照。下面每一行都在写出事件之前返回 JSON，形状为 `{"error":"..."}`。只返回第一处匹配：

| 条件 | 状态码 | `error` |
|---|---|---|
| 配置读不出来或 TOML 无法解析 | 500 | 无法读取模型配置 |
| 地址为空 | 400 | 尚未填写 API 地址 |
| 地址非空但不合法 | 400 | API 地址无效 |
| 协议不是两个值之一 | 400 | 协议无效 |
| 模型 ID 为空或含空白 | 400 | 模型 ID 无效 |
| 模型名称为空 | 400 | 模型名称不能为空 |
| 模型 ID 重复 | 400 | 模型 ID 不能重复 |
| 密钥未填写 | 400 | 尚未填写 API 密钥 |
| 默认模型为空 | 400 | 尚未设置默认模型 |
| 默认模型不在列表中 | 400 | 默认模型无效 |
| Anthropic 合并后第一条不是 `user` | 400 | 消息顺序无法提交给 Anthropic |
| 响应头尚未返回就得到非 2xx | 502 | 上游请求失败（状态码） |
| 响应头尚未返回就断开 | 502 | 上游请求失败 |
| 响应头尚未返回，握手超过 30 秒，或从发出上游请求起超过 5 分钟 | 502 | 上游超时 |

502 不回传上游响应体。

上游状态为 2xx 后才开始事件流，响应为 `text/event-stream; charset=utf-8`，并带 `Cache-Control: no-cache`。每个事件只有一行 `data`，写完立即刷新：

```
event: delta
data: {"text":"片段"}

event: done
data: {}

event: error
data: {"error":"上游请求失败"}
```

`delta` 的 `text` 是助手可见回复的一段，JSON 字符串会转义换行。按顺序拼起来就是整段回复。不发送推理文本。正常结束时发送 `done` 并结束响应。事件流一旦开始，之后的失败都用 `error` 事件，即使还没有任何 `delta`。已经发送过 `error` 之后不再发送 `done`。

2xx 之后无法识别的行跳过。响应体正常结束时发送 `done`，即使没有任何 `delta`。连接中途断开时发送 `error`，句子为 `上游请求失败`。事件流开始后总时长超过 5 分钟时，句子为 `上游超时`。页面断开连接时取消上游请求，不再写事件。

日志可以记下协议、默认模型 ID、上游状态码和耗时。日志里不写密钥，也不写 `messages`。

## 协议适配器

两个适配器收到的是已经校验过的消息、默认模型 ID、去掉末尾斜杠的地址和密钥。

**OpenAI Chat Completions。** `POST {地址}/chat/completions`。请求头为 `Authorization: Bearer <密钥>` 和 `Content-Type: application/json`。请求体含 `model`、`stream: true`，以及原顺序的 `messages`。不合并角色，不抽出 `system`，不发送温度或 `max_tokens`。

上游 SSE 里，`choices[0].delta.content` 的非空字符串成为一个 `delta`。只看第一条 choice。忽略空内容、角色占位、工具调用和推理字段。`data: [DONE]`，或 2xx 响应体正常结束时，发送 `done`。某一行 `data` 是带 `error` 字段的对象时，按流内失败处理，句子为 `上游请求失败`。

**Anthropic Messages。** `POST {地址}/v1/messages`。请求头为 `x-api-key: <密钥>`、`anthropic-version: 2023-06-01` 和 `Content-Type: application/json`。所有 `system` 消息按原顺序用 `\n\n` 拼成顶层 `system`；没有则不带该字段。其余消息保持相对顺序，连续的同角色消息也用 `\n\n` 合并。合并后只剩 `user` 与 `assistant`，因此角色必然交替。若第一条不是 `user`，在访问上游之前返回 400，`消息顺序无法提交给 Anthropic`。`max_tokens` 固定为 `4096`。`model` 为默认模型 ID，`stream` 为 `true`。不发送温度。

`content_block_delta` 且 `delta.type` 为 `text_delta` 时，非空的 `delta.text` 成为一个 `delta`。忽略 `ping`、消息起止、内容块起止和思考增量。`message_stop`，或 2xx 响应体正常结束时，发送 `done`。上游的 `error` 事件按流内失败处理，句子为 `上游请求失败`。

两个适配器都不把密钥写入日志。响应头尚未返回时的非 2xx、断开和超时，返回上一节的 JSON 502。事件流开始之后的断开、超时和上游错误对象，发送 `error` 事件。

## 短脚本

`web/src/llm/chat-client.ts` 导出组请求、读流和拼文本的函数，不触碰 `globalThis`。Vite 的入口是 `web/src/llm/chat-global.ts`，它调用该函数并设置 `globalThis.Mino.chat`。产物文件名固定为 `internal/ui/dist/sdk/llm.js`。工作台的 `index.html` 和 Markdown viewer 不引用它。与现有 UI 一样，这个产物提交进 `internal/ui/dist`，因此不跑 npm 也能被 Go 嵌入。`GET /api/dev/resource/sdk/llm.js` 原样返回该文件，`Content-Type` 为 `text/javascript; charset=utf-8`，`Cache-Control` 为 `no-cache`。

页面这样引入：

```html
<script src="/api/dev/resource/sdk/llm.js"></script>
```

脚本设置 `globalThis.Mino.chat`。仅当 `Mino` 是非 `null`、非数组的普通对象时保留其字段并写入 `chat`；否则将 `Mino` 设为 `{ chat }`。

```js
const reply = await Mino.chat(messages, function (text) {
  output.textContent += text
})
```

`messages` 原样作为 `POST /api/dev/llm/chat` 的请求体，脚本不添加 `model`。只传一个参数，或第二个参数是 `undefined` 时，不调用文本回调。第二个参数是其他非函数值时，不发请求，Promise 以 `message` 为 `onText 必须是函数` 拒绝。传入函数时，每收到一个 `delta` 就用该段 `text` 调用一次。返回的 Promise 在 `done` 时兑现为按顺序拼好的完整字符串。

失败时 Promise 拒绝。JSON 错误和流内 `error` 的 `Error.message` 都是接口给出的 `error` 句子。响应用不上上述形状时，`message` 为 `请求失败`。

第三个参数省略或是 `undefined` 时，没有 `signal`。传入时必须是非 `null` 对象，脚本只读取它的 `signal`。`signal` 省略则不取消。`signal` 有值但没有 `abort` 方法时，不发请求，`message` 为 `请求无效`。调用时 `signal` 已经 abort，或随后 abort，都中止 `fetch`，Promise 以 `message` 为 `已取消` 拒绝。`onText` 抛出异常时，脚本中止 `fetch`，并以该异常拒绝。连接断开后，服务器取消上游请求。

## 设置页

侧栏分类为三项，顺序是「预览」「工作区」「模型」。从资源管理器进入设置时仍选中「预览」。折叠仍保留分类和未保存草稿。切回资源管理器仍丢掉整个设置会话，包括模型草稿。已经发出的保存不因切换分类、折叠或离开设置而取消。

模型草稿与工作区草稿分开。进入设置时读取 `GET /api/dev/llm/settings`。读取结果只在用户还没改过模型草稿时写入。读取失败只影响「模型」页：显示错误句子和重试。工作区的读取与保存保持独立，其请求体仍不含模型字段。

「模型」使用和工作区相同的字段外壳：标题、控件、一行说明。说明只解释这个值是什么。底部有保存按钮和一句状态。空闲句是「保存后，下次对话即生效。」成功句是「已保存。下次对话即生效。」失败时状态句就是接口或本地校验的那句错误。保存进行中，这一页的控件和保存按钮禁用。

| 字段 | 控件 | 说明 |
|---|---|---|
| 显示名 | 单行文本 | 这套连接在设置里的名字。 |
| API 地址 | 单行文本 | OpenAI 兼容填到 `/v1`。Anthropic 填源站根。 |
| 协议 | 一行两段：OpenAI、Anthropic | OpenAI 走 Chat Completions。Anthropic 走 Messages。 |
| API 密钥 | `type="password"`、`autocomplete="new-password"` 的单行文本，另有「清除密钥」 | 只写在本机。留空表示不修改。 |
| 模型 | 每行是模型 ID、名称、默认单选和「删除」 | 每条包含模型 ID 和显示名。对话使用标为默认的那一条。 |

协议两段对应 `openai-completions` 与 `anthropic-messages`。空连接打开时选中 OpenAI。

密钥框始终以空白打开，不回填已保存的密钥。框下另有一行状态，按下面的顺序只显示第一句匹配：「保存后替换密钥」（输入去掉空白后非空）、「保存后删除密钥」（已标记清除且输入为空）、「已填写」（服务端密钥仍在，且输入为空、尚未标记清除）、「未填写」。点「清除密钥」后若又输入非空密钥，按第一句处理并提交该字符串。「清除密钥」只在状态为「已填写」时出现。保存时：状态是「保存后替换密钥」就提交去掉空白后的字符串；状态是「保存后删除密钥」就提交 `null`；其余情况不带 `apiKey`。

列表下有「添加模型」。加上第一行时，该行成为默认。删掉当前默认行时，若还剩别的行，第一行成为默认；若已经没有行，默认清空。保存时先丢掉两侧去掉空白后都为空的行。若被丢掉的行正是默认行，且还剩别的行，第一行成为默认；若一行不剩，默认清空。然后才做本地校验：只填了一侧时不发请求，状态句为「模型 ID 和名称都要填写」。模型 ID 含空白时不发请求，状态句为「模型 ID 无效」。模型 ID 重复时不发请求，状态句为「模型 ID 不能重复」。

`docs/config.md` 开头和 README 的设置段改为「预览」「工作区」「模型」三项，并指向 `docs/llm.md`。`docs/llm.md` 写明字段、保存后下次对话生效、密钥不回读，以及页面如何引用 `/api/dev/resource/sdk/llm.js`。模型配置不写入 `docs/config.md` 的 `config.toml` 键列表。

## 示例

`example/playground/chat.html` 是一页自包含示例。它引入 `/api/dev/resource/sdk/llm.js`，有一个输入框和「发送」按钮。提交时禁用按钮，清空输出区，把输入框的文本作为单条 `user` 消息调用 `Mino.chat`，并用 `onText` 把片段追加到输出区。成功或失败后都重新启用按钮。失败时输出区显示 `error.message`。未配置时，用户看到的就是接口返回的那句错误。

## 测试

自动测试不访问真实的模型服务。上游用测试里的假 HTTP 服务器代替。

Go：

- 缺文件时得到空连接。保存后 `llm.toml` 不含密钥，`llm-key` 权限为 `0600`。省略、替换、`null` 三种密钥写法。设置接口的 400 与 500。损坏文件返回 `无法读取模型配置`。
- OpenAI 适配器核对路径、`Authorization`、`stream: true` 和消息原样转发；`delta.content` 成为片段；推理字段被忽略；`[DONE]` 或正常结束成为 `done`；非 2xx 且没有片段时成为 502。
- Anthropic 适配器核对 `x-api-key`、`anthropic-version` 和 `max_tokens: 4096`；`system` 被抽出并合并；连续同角色被合并；第一条不是 `user` 时返回 400 且不发上游请求；`text_delta` 成为片段；思考增量被忽略。
- HTTP 层拒绝对话里的 `model`；缺地址、密钥或默认模型时返回对应的 400；成功响应是按顺序的 `delta` 和 `done`；客户端断开后上游请求被取消；设置的 `GET` 与成功的 `PUT` 都不含密钥；`GET /api/dev/resource/sdk/llm.js` 的类型是 JavaScript。

Vitest：

- `chat-client` 用假的 `fetch` 核对：请求体没有 `model`；`onText` 按片段调用；Promise 兑现为拼好的全文；JSON 错误和流内 `error` 都会拒绝；`abort` 后以 `已取消` 拒绝。
- 设置页核对分类顺序、密钥框以空白打开、保存请求里密钥的三种写法、两侧都空的行被丢掉、只填一侧或重复 ID 时不发请求，以及成功状态句。

## 文档

实现时同步这四处：

- 新增 `docs/dev-api.md`，写明能力接口 `/api/dev/<能力>/` 与标准库 `/api/dev/resource/<分类>/` 两条约定，并列出 `POST /api/dev/llm/chat`、`GET`/`PUT /api/dev/llm/settings`、`GET /api/dev/resource/sdk/llm.js`
- 新增 `docs/llm.md`
- `docs/config.md` 与 README 中设置分类的那句
- 本说明里列出的接口、错误句子和文件名。后续改动先改本说明再改代码
