# 单页 HTML 的 HTTP 代发

**Date:** 2026-11-18
**Status:** Approved
**Scope:** 工作区里的单页 HTML 通过 Mino 代发一次文本 HTTP。调用和短脚本按 `/api/dev` 的约定放置。没有设置页，也没有配置文件。

## Problem

工作区里的单页 HTML 与工作台同源，可以调用 `/api/*`。浏览器会按 CORS 拦住它们对许多外部地址的请求。页面今天没有一条由本机代发、并把状态码、响应头和文本正文交回来的途径。

## Goals

1. `POST /api/dev/http/fetch` 接受方法、URL、请求头和文本正文。
2. 上游已经给出响应时，包含 4xx、5xx 和 3xx，Mino 返回 200 和 `{ status, headers, body }`。`body` 是收完的文本。
3. Mino 没能完成这次交换时，返回 4xx 或 5xx 和 `{ error }`。
4. 页面可以用 `/api/dev/resource/sdk/http.js` 里的 `Mino.http(request, options)` 完成这次调用。
5. 允许任意带主机的 `http` 或 `https` 绝对地址，包含本机、局域网和 IPv6。
6. 不跟随重定向。3xx 按一次已完成的上游响应返回。
7. 超时和体积是固定上限。不写入配置，也没有设置接口。

## Non-Goals

- 设置页、允许主机列表、配置文件
- 二进制、流、分片上传、把正文解释为表单字段
- 从浏览器抄 Cookie，或自动补 `Content-Type`
- WebSocket
- 为这套接口增加登录或单独的来源校验。现有的 Host 检查仍然包住全部路由
- 改动 `/api/config`、`/api/tree`、`/api/search`、`/api/meta`、`/api/events`、`/api/raw/`、`/api/html/`，也不改 `/api/dev/llm/`
- 出站请求套用入站的 Host 允许列表。入站检查只决定这个路由能否被调用

## Approach

页面提交一次 Mino 自己的 JSON 请求。服务端校验后用本机网络访问该 URL，把上游响应收成状态码、头和文本。短脚本只包这一次调用。

四块各自只有一个职责：

| 单元 | 做什么 | 依赖 |
|---|---|---|
| 请求校验 | 解析 JSON，检查方法、地址、头和正文 | 无 |
| 出站调用 | 发起请求，把上游响应收成状态码、头和文本 | 校验后的请求 |
| `POST /api/dev/http/fetch` | HTTP 入口 | 上面两块 |
| 短脚本 | 浏览器里的 `Mino.http` | 这个入口 |

校验和出站放在 `internal/httpcall`。路由写在 `internal/server`，与 `/api/dev/llm/` 一样。短脚本沿用现有的 Vite 入口，产物是 `internal/ui/dist/sdk/http.js`。

一次调用的路径是：单页 HTML → `Mino.http` → `POST /api/dev/http/fetch` → 校验 → 出站 → 上游响应 → `{ status, headers, body }`。

## 路径约定

按 `docs/dev-api.md` 已有的两类约定放置。这一版新增的路径只有这两条：

| 方法与路径 | 谁调用 | 作用 |
|---|---|---|
| `POST /api/dev/http/fetch` | 工作区 HTML | 代发一次 HTTP |
| `GET /api/dev/resource/sdk/http.js` | 工作区 HTML | HTTP 短脚本 |

没有 `GET` 或 `PUT /api/dev/http/settings`。实现时先改 `docs/dev-api.md`，把路径表从四条改为六条，并写上这两条。标准库仍只有 `sdk` 这一类。

## 请求

`POST /api/dev/http/fetch` 的请求体是一个 JSON 对象。先读原始字节，上限 1 MiB（1048576 字节）。读失败或超过上限时返回 400，`请求无效`。

根必须是恰好一个 JSON 对象。只认 `method`、`url`、`headers`、`body`。JSON 不合法、根类型不对、含未知字段、某个字段类型不对，都返回 400，`请求无效`。`headers` 不写表示没有额外请求头。`body` 不写表示没有正文。写了 `headers` 就必须是对象，键和值都是字符串。写了 `body` 就必须是字符串。`null`、数组和数字都算类型不对。

通过形状检查后，按下面的顺序只返回第一处失败：

| 顺序 | 条件 | 状态码 | `error` |
|---|---|---|---|
| 1 | `method` 去掉首尾空白后不是 `GET`、`HEAD`、`POST`、`PUT`、`PATCH`、`DELETE` | 400 | 方法无效 |
| 2 | `url` 去掉首尾空白后不是带主机的 `http` 或 `https` 绝对地址，或带有用户信息，或带有片段 | 400 | 地址无效 |
| 3 | 某个请求头的名字不是合法字段名，值含有 `\r` 或 `\n`，或名字不区分大小写地属于拒绝名单 | 400 | 请求无效 |
| 4 | 方法是 `GET` 或 `HEAD`，且 `body` 是非空字符串 | 400 | 请求无效 |

`method` 和 `url` 缺失已经在形状检查时返回 `请求无效`。空白组成的 `method` 走到第 1 行，空白组成的 `url` 走到第 2 行。

地址用解析后的结果判断：scheme 是 `http` 或 `https`，host 非空，没有 user（用户名为空也算有），片段为空。可以带端口和查询串。本机名、回环、局域网地址和 IPv6 主机都按这一条放行。

请求头的名字按 HTTP 字段名的规范形式发给上游。页面写 `content-type` 时，上游看到 `Content-Type`。合法字段名非空，且每个字符都属于 HTTP token（RFC 9110 `tchar`）。拒绝名单是 `Host`、`Content-Length`、`Transfer-Encoding`、`Connection`、`Keep-Alive`、`Upgrade`、`TE`、`Trailer`、`Proxy-Connection`。`Authorization` 和 `Cookie` 可以由页面写上。Mino 不从浏览器抄 Cookie，也不补 `Content-Type`。

`body` 不写，或是空字符串，都表示没有正文。其他方法把该字符串的 UTF-8 字节发给上游，并由传输层写下 `Content-Length`。

## 响应

上游给出完整响应，且正文能按下面的规则收成文本时，Mino 返回 200，`Content-Type` 为 `application/json`。形状固定为这三个字段：

```json
{ "status": 201, "headers": { "Content-Type": "application/json" }, "body": "{\"id\":1}" }
```

`status` 是上游状态码。`headers` 是对象；上游没有可返回的头时是 `{}`，不是 `null`。头名用规范形式。同一个名字有多条值时，按接收顺序用逗号加空格拼成一个字符串，`Set-Cookie` 也按这一条拼接。不返回这些头：`Connection`、`Keep-Alive`、`Proxy-Connection`、`Transfer-Encoding`、`TE`、`Trailer`、`Upgrade`、`Content-Length`、`Content-Encoding`。不读取响应 trailer。`body` 是完整文本，空正文是 `""`。响应里没有 `error`。

3xx 使用同一形状。`Location` 留在 `headers` 里。Mino 不再请求下一个地址。1xx 由传输层处理，不作为交回的响应。

传输层可以声明接受压缩，并在读取前解压。交回的 `body` 是解压后的文本。页面若自己写了 `Accept-Encoding`，传输层不再自动解压；正文仍必须是合法 UTF-8，否则按下一节返回 `响应不是文本`。

## 失败与限制

下面每一行都返回 JSON，形状为 `{"error":"..."}`。Mino 不把上游正文放进错误响应。

| 条件 | 状态码 | `error` |
|---|---|---|
| 请求形状、请求头或 `GET`/`HEAD` 的正文不合法 | 400 | 请求无效 |
| 方法不在六种之内 | 400 | 方法无效 |
| 地址不合法 | 400 | 地址无效 |
| 解压后的正文字节超过 1 MiB（1048576 字节） | 502 | 响应超过上限 |
| 正文字节不是合法 UTF-8，或 `Content-Type` 带了 `charset` 且其值不是 `utf-8` | 502 | 响应不是文本 |
| 响应头返回前连接、DNS 或 TLS 失败 | 502 | 上游请求失败 |
| 从发出上游请求到正文收完超过 30 秒 | 502 | 上游超时 |

读取正文时最多再多读 1 字节，用来判断是否超过 1 MiB。超过时不返回已读到的部分。`charset` 按媒体类型参数解析，去掉引号和两侧空白后做不区分大小写的比较。只有 `utf-8` 可以通过。没有 `charset`，或 `Content-Type` 无法解析时，只要求字节是合法 UTF-8。空正文是合法文本。客户端的 `Timeout` 和 context 的 30 秒截止都算「上游超时」。

页面断开时取消上游请求，不再写响应。取消本身不是 `上游超时`。

完成交换时，日志记下方法、`url.Host`（主机与端口）、上游状态码和耗时。没能完成时，日志记下方法、`url.Host`、Mino 的状态码和 `error`。页面断开时不写响应，日志仍记下方法、`url.Host` 和耗时，上游状态码记为 0。路径、查询串、请求头、响应头和正文都不进日志。

## 出站调用

`internal/httpcall` 导出校验函数和一次调用函数。调用函数接收请求的 context、一个 `*http.Client` 和校验后的请求。

服务器持有一个客户端：克隆默认传输，`ResponseHeaderTimeout` 与 `Timeout` 都是 30 秒，`CheckRedirect` 返回 `http.ErrUseLastResponse`。入口用请求的 context 再加上 30 秒截止来调用。页面断开时，这个 context 被取消。

除页面给出的头，以及传输层自己写的 `Content-Length` 和压缩声明外，不添加 `Forwarded`、`X-Forwarded-For` 或 `Via`。

## 短脚本

`web/src/http/http-client.ts` 导出 `http`，不碰 `globalThis`。Vite 的入口是 `web/src/http/http-global.ts`，它调用安装函数并设置 `globalThis.Mino.http`。产物文件名固定为 `internal/ui/dist/sdk/http.js`。工作台的 `index.html` 和 Markdown viewer 不引用它。与现有 UI 一样，这个产物提交进 `internal/ui/dist`，因此不跑 npm 也能被 Go 嵌入。`GET /api/dev/resource/sdk/http.js` 原样返回该文件，`Content-Type` 为 `text/javascript; charset=utf-8`，`Cache-Control` 为 `no-cache`。嵌入文件缺失时与大模型脚本一样返回 500，正文为 `embedded UI unavailable`。

页面这样引入：

```html
<script src="/api/dev/resource/sdk/http.js"></script>
```

脚本设置 `globalThis.Mino.http`。仅当 `Mino` 是非 `null`、非数组的普通对象时保留其字段并写入 `http`；否则将 `Mino` 设为 `{ http }`。因此它与 `Mino.chat` 谁先加载都可以。

```js
const result = await Mino.http({
  method: "POST",
  url: "https://example.com/v1/items",
  headers: { "Content-Type": "application/json" },
  body: "{\"name\":\"a\"}"
})
```

`request` 原样作为 `POST /api/dev/http/fetch` 的 JSON 请求体，脚本不添加字段，也不在本地检查方法、地址、头或正文。

第二个参数省略或是 `undefined` 时，没有 `signal`。传入时必须是非 `null` 对象，脚本只读取它的 `signal`。`signal` 省略则不取消。`signal` 有值但不是 `AbortSignal` 时，不发请求，`message` 为 `请求无效`。调用时 `signal` 已经 abort，或随后 abort，都中止 `fetch`，Promise 以 `message` 为 `已取消` 拒绝。

Mino 返回 200 时，`status` 必须是数字，`headers` 必须是非 `null`、非数组的对象且每个值都是字符串，`body` 必须是字符串。通过则兑现为 `{ status, headers, body }`，多出来的字段忽略。形状不对时以 `请求失败` 拒绝。其他状态码读取 JSON 里的 `error` 字符串并以此拒绝；读不到这句时以 `请求失败` 拒绝。导出的函数另有第三个参数，测试用它换上假的 `fetch`。`Mino.http` 的公开参数只有 `request` 和 `options`。

## 示例

`example/playground/http.html` 是一页自包含示例。它引入 `/api/dev/resource/sdk/http.js`，有方法文本框（默认 `GET`）、URL 文本框、正文文本域和「发送」按钮。提交时禁用按钮，清空输出区，调用 `Mino.http({ method, url, body })`，其中 `body` 是文本域的当前字符串，不传 `headers`。成功时输出区写入 `JSON.stringify(result, null, 2)`。失败时输出区写入 `error.message`。成功或失败后都重新启用按钮。

## 测试

自动测试不访问真实的外部服务。上游用测试里的假 HTTP 服务器代替。

Go：

- 形状不合法、未知字段、超过 1 MiB，返回 400 `请求无效`。`get`、空白方法返回 400 `方法无效`。带用户信息、带片段、缺少主机的地址返回 400 `地址无效`。拒绝名单里的头，以及值中含换行的头，返回 400 `请求无效`。`GET` 配非空 `body` 返回 400 `请求无效`。`GET` 配空 `body` 可以发出。
- 上游 404 时，Mino 仍返回 200，JSON 的 `status` 为 404，`body` 为上游文本。3xx 不跟随，`Location` 出现在 `headers` 里。
- 解压后的正文超过 1 MiB 时返回 502 `响应超过上限`，响应里没有那一段正文。非 UTF-8 或 `charset` 不是 `utf-8` 时返回 502 `响应不是文本`。连接失败返回 502 `上游请求失败`。超过 30 秒返回 502 `上游超时`。
- 客户端断开后上游请求被取消，且没有写出 JSON。日志不含查询串、请求头和正文。
- `GET /api/dev/resource/sdk/http.js` 返回 200，类型是 `text/javascript; charset=utf-8`，并带 `Cache-Control: no-cache`。

Vitest：

- `http-client` 用假的 `fetch` 核对：请求体就是传入对象；200 且形状正确时兑现为 `{ status, headers, body }`；非 200 的 `error` 会拒绝；形状不对时以 `请求失败` 拒绝；`abort` 后以 `已取消` 拒绝；`options` 不是对象时不发请求。
- 安装函数在已有 `Mino.chat` 时保留 `chat` 并写入 `http`。

文档测试读 `docs/dev-api.md`、`docs/http.md` 和 `example/playground/http.html`，确认两条新路径、脚本地址和 `Mino.http(request, options)` 都写在对应文件里。

## 文档

实现时同步这三处：

- `docs/dev-api.md` 的路径表加上 `POST /api/dev/http/fetch` 和 `GET /api/dev/resource/sdk/http.js`，并把「四条」改为「六条」
- 新增 `docs/http.md`，写明四个字段、1 MiB 与 30 秒的上限、不跟随重定向、「失败与限制」里的错误句子，以及脚本标签和 `Mino.http(request, options)`
- README「安全性」里说明同源页面可以调用 `/api/*` 的那段末尾加一句，指向 `docs/http.md`

设置页不增加分类。`docs/config.md` 不增加键。
