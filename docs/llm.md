# 模型

设置里的「模型」维护一套连接。非密钥字段在 `<dir>/.mino/llm.toml`。密钥单独放在 `<dir>/.mino/llm-key`，不进 `llm.toml`，也不从设置接口回读。保存后，下次对话即生效。

五个字段是显示名、API 地址、协议、API 密钥、模型。

## 显示名

- 键名：`display_name`
- 类型：文本
- 默认值：空
- 何时生效：下次对话
- 设置位置：模型 / 显示名
- 说明：这套连接在设置里的名字。去掉首尾空白后不能为空。

## API 地址

- 键名：`base_url`
- 类型：文本
- 默认值：空
- 何时生效：下次对话
- 设置位置：模型 / API 地址
- 说明：OpenAI 兼容填到 `/v1`。Anthropic 填源站根。去掉首尾空白和末尾斜杠后，必须是带主机的 `http` 或 `https` 绝对地址。

## 协议

- 键名：`protocol`
- 类型：短枚举，`openai-completions` / `anthropic-messages`
- 默认值：`openai-completions`
- 何时生效：下次对话
- 设置位置：模型 / 协议
- 说明：OpenAI 走 Chat Completions。Anthropic 走 Messages。

## API 密钥

- 文件：`.mino/llm-key`
- 类型：文本
- 默认值：未填写
- 何时生效：下次对话
- 设置位置：模型 / API 密钥
- 说明：只写在本机。留空表示不修改。密钥框以空白打开，不回填已保存的密钥。

文件内容是去掉首尾空白后的密钥，不加额外换行。权限为 `0600`；保存时若文件已存在，也把权限收到 `0600`。`GET /api/dev/llm/settings` 与成功的 `PUT` 都不返回密钥，只报告是否已填写。

## 模型

- 键名：`models`，默认模型是 `default_model`
- 类型：有序列表。每条有 `id` 和 `name`
- 默认值：空列表，默认模型为空
- 何时生效：下次对话
- 设置位置：模型 / 模型
- 说明：每条包含模型 ID 和显示名。对话使用标为默认的那一条。调用方不传模型。

`id` 去掉首尾空白后不能为空，且不能含空白，同一列表里不能重复。`name` 去掉首尾空白后不能为空，可以含空格。列表至少有一条时，`default_model` 必须等于其中一条的 `id`。列表为空时，它必须为空。保存时保持提交顺序。

## 密钥写法

`PUT /api/dev/llm/settings` 整份替换非密钥字段。`apiKey` 有三种写法：

- 请求里没有 `apiKey`：保留原密钥。只含空白的字符串同样视为没有写密钥。
- 非空字符串：去掉首尾空白后替换密钥。
- JSON `null`：删除密钥文件。

密钥视为已填写，当且仅当 `.mino/llm-key` 存在且去掉首尾空白后非空。保存只做本地校验，不向上游发请求。

## 页面引用

```html
<script src="/api/dev/resource/sdk/llm.js"></script>
```

```js
Mino.chat(messages, onText)
```

`messages` 是 `{ role, content }` 数组，原样作为 `POST /api/dev/llm/chat` 的请求体，脚本不添加 `model`。`onText` 每收到一段助手可见文本就调用一次。
