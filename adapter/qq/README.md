# QQ 官方机器人

使用 QQ API v2 的 WebSocket 网关。默认只启动本地适配器。启用 QQ 时取消 main.go 中 QQ 导入和启动示例的注释。

首次调用 qq.LoadConfig("qq.json") 会生成 config/qq.json。填写 token.AppId 和 token.AppSecret 后重新启动。旧 token.Token 已停用。请勿提交密钥。intents 填位号，例如 [25] 订阅群和单聊事件。群全量消息还需要在平台开启对应权限。

Start 异步启动，Connected 在 READY 或 RESUMED 后为真。Close 取消连接和重试，每个实例只启动一次。原 qq.NewConfig("qq.json").Run() 仍可使用。读取会话使用 GetReady()。旧 Connect、Listen、Resume 和 SendPayload 由内部连接循环接管。

- client.go 缓存和刷新 QQBot 凭证，HTTP 401 或平台错误码 40011027 只重试一次。
- gateway.go 管理心跳、会话恢复和补发。run.go 管理实例注册和退出。
- event.go 解析私聊、群聊、频道和频道私信。群聊优先使用 group_openid 和 member_openid。群 @ 事件已由平台移除唤醒前缀，其他成员按正文顺序写入 AtList。
- send.go 统一发送目标和被动回复序号。SendCustom 接受 JSON 字符串、字节或可序列化对象，调用方自行提供 msg_id、msg_seq 等字段。

运行 go test -race ./adapter/qq 可执行本地模拟测试，无需真实凭证。

## 接入引擎

将 qq.LoadConfig 返回的 *qq.Service 交给 app.Use，随后由 app.Run(shutdown) 统一启动和关闭。事件中的 ctx.Bot 类型为 *qq.Bot。WS 会话和 API 请求使用同一账号。

消息构造和类型已移入 qq 包。原来导入 adapter/qq/qqmsg 的代码改为导入 adapter/qq，并将 qqmsg.Content、qqmsg.KV 等改为 qq.Content、qq.KV。插件仍可直接使用 ctx.Send 和 ctx.SendCustom。
