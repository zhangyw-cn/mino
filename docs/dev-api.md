# 开发接口

`/api/dev/` 下面分两类，互不混放。

能力接口放在 `/api/dev/<能力>/`。一项能力的调用和设置读写都在它自己的这一段里。不挂到 `/api/` 根上，也不把脚本放进能力目录。

给前端用的标准库放在 `/api/dev/resource/<分类>/`。分类是这一层目录名。新的分类先写进本文，再实现。

已经存在的路径只有这六条：

| 方法与路径 | 谁调用 | 作用 |
|---|---|---|
| `POST /api/dev/llm/chat` | 工作区 HTML | 流式对话 |
| `GET /api/dev/llm/settings` | 设置页 | 读取连接，不返回密钥 |
| `PUT /api/dev/llm/settings` | 设置页 | 保存连接 |
| `GET /api/dev/resource/sdk/llm.js` | 工作区 HTML | 大模型短脚本 |
| `POST /api/dev/http/fetch` | 工作区 HTML | 代发一次 HTTP |
| `GET /api/dev/resource/sdk/http.js` | 工作区 HTML | HTTP 短脚本 |

新增或改动这些路径时先改本文。
