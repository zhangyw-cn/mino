# HTTP

工作区里的单页 HTML 可以让本机 Mino 代发一次 HTTP。没有设置页，也没有配置文件。

请求体上限 1 MiB。响应正文上限 1 MiB。整次交换上限 30 秒。不跟随重定向。

## 请求

`POST /api/dev/http/fetch` 的请求体是一个 JSON 对象，只含这四个字段：

- `method`：去掉首尾空白后只能是 `GET`、`HEAD`、`POST`、`PUT`、`PATCH`、`DELETE`。
- `url`：去掉首尾空白后必须是带主机的 `http` 或 `https` 绝对地址。可以带端口和查询串。不能带用户信息或片段。本机和局域网地址可以。
- `headers`：可以不写。写了就是字符串到字符串的对象。名字按规范形式发给上游，`content-type` 会变成 `Content-Type`。同一个名字写两次无效。不能使用 `Host`、`Content-Length`、`Transfer-Encoding`、`Connection`、`Keep-Alive`、`Upgrade`、`TE`、`Trailer`、`Proxy-Connection`。`Authorization` 和 `Cookie` 由页面自己提供。
- `body`：可以不写。不写或空字符串表示没有正文。`GET` 和 `HEAD` 不能带非空正文。

## 响应

上游给出响应时，包含 3xx、4xx 和 5xx，Mino 返回 200 和 `{ status, headers, body }`。`status` 是上游状态码。`headers` 没有头时是 `{}`。`body` 是收完的文本，空正文是 `""`。3xx 的 `Location` 留在 `headers` 里。

Mino 没能完成交换时返回 `{ "error": "..." }`。句子是 `请求无效`、`方法无效`、`地址无效`、`响应超过上限`、`响应不是文本`、`上游请求失败`、`上游超时`。

## 页面引用

```html
<script src="/api/dev/resource/sdk/http.js"></script>
```

```js
const result = await Mino.http(request, options)
```

`request` 原样作为 `POST /api/dev/http/fetch` 的请求体。`options` 可以不传；传入时只认 `signal`。