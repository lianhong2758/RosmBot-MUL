# QQ 官方机器人

使用 QQ API v2 的 WebSocket 网关。当前 main.go 已注册 QQ 和 Local。

首次调用 qq.LoadConfig("qq.json") 会生成 config/qq.json。填写 token.AppId 和 token.AppSecret 后重新启动。旧 token.Token 已停用。请勿提交密钥。intents 填位号，例如 [25] 订阅群和单聊事件。群全量消息还需要在平台开启对应权限。

Start 异步启动，Connected 在 READY 或 RESUMED 后为真。Close 取消连接和重试，每个实例只启动一次。原 qq.NewConfig("qq.json").Run() 仍可使用。读取会话使用 GetReady()。旧 Connect、Listen、Resume 和 SendPayload 由内部连接循环接管。

- client.go 缓存和刷新 QQBot 凭证，HTTP 401 或平台错误码 40011027 只重试一次。
- gateway.go 管理心跳、会话恢复和补发。run.go 管理实例注册和退出。
- event.go 解析私聊、群聊、频道和频道私信。群聊优先使用 group_openid 和 member_openid。群 @ 事件已由平台移除唤醒前缀，其他成员按正文顺序写入 AtList。
- send.go 统一发送目标和被动回复序号。SendCustom 接受 JSON 字符串、字节或可序列化对象，调用方自行提供 msg_id、msg_seq 等字段。

构建和人工核查步骤见[维护手册](../../doc/maintenance.md)。

## 接入引擎

将 qq.LoadConfig 返回的 *qq.Service 交给 app.Use，随后由 app.Run(shutdown) 统一启动和关闭。事件中的 ctx.Bot 类型为 *qq.Bot。WS 会话和 API 请求使用同一账号。

消息构造和类型已移入 qq 包。原来导入 adapter/qq/qqmsg 的代码改为导入 adapter/qq，并将 qqmsg.Content、qqmsg.KV 等改为 qq.Content、qq.KV。插件仍可直接使用 ctx.Send 和 ctx.SendCustom。

## 发送消息

插件导入 `adapter/qq` 和 `message`。以下示例彼此独立。`ctx.Send` 根据当前事件选择接口，返回值的 `code` 为 `"0"` 表示成功，失败原因见 `state`。群和单聊的 `msg_seq` 按原消息 ID 自动递增。发送前会检查目标和消息组合，避免无效请求先上传文件。

```go
ctx.Send(message.Text("你好"))
ctx.Send(qq.Markdown("## 使用说明\n**帮助** [查看文档](https://bot.q.qq.com/)"))
ctx.Send(qq.Markdown("请选择操作"),
    qq.Buttons([]qq.H{qq.CommandButton("帮助", "帮助"), qq.CommandButton("菜单", "菜单")}))
ctx.Send(qq.Card("使用说明", "查看完整说明", "https://example.com/help", "https://example.com/help.png"))
```

群和单聊可直接发送 Markdown。频道需要平台开通权限。Markdown 不能混发普通文本、Ark 或独立媒体段。模板兼容入口为 `qq.MarkdownTemplate(id, qq.KV{Key: "name", Value: []string{"小明"}})`。键盘模板用 `qq.Keyboard(id)`，自定义键盘的每一行是一个 `[]qq.H`，可按官方字段配置跳转、回调或指令。发送按钮不会自动注册回调处理器。

### 回复与主动发送

- 默认使用当前 `msg_id` 被动回复。`message.Reply()` 额外展示引用，群和单聊从事件提取 `msg_idx`，缺少索引时退回普通回复。引用机器人发出的消息可用 `message.ReplyOther(result["ref_idx"])`，频道使用 `result["id"]`。
- `ctx.Send(qq.Active(), message.Text("通知"))` 主动发送到当前目标。`qq.EventReply(eventID)` 改用事件 ID，`qq.Wakeup()` 用于单聊互动召回。三种模式互斥，权限和额度由 QQ 校验。
- `ctx.SendCustom` 直接发送原始请求体，自行管理消息类型、回复 ID 和序号。不要与同一消息的自动序号冲突。

### 媒体

```go
ctx.Send(message.ImageByte(pngBytes))
ctx.Send(message.Video("file://D:/media/demo.mp4"))
ctx.Send(qq.Voice("https://example.com/demo.silk"))
ctx.Send(qq.File("file://D:/media/report.pdf", "report.pdf"))
```

群和单聊支持 HTTP(S)、`url://`、`consturl://`、`base64://` 和 `file://`。本地文件路径只能来自可信配置。二进制最多 5 MiB 直接上传，超过后分片，最大 200 MiB。当前实现会将整个文件读入内存。`qq.UpFile` 返回的 `FileINFO` 可通过 `qq.Uploaded` 在原目标和有效期内复用。Markdown 内嵌图片可调用 `qq.UploadMarkdownImage(ctx, pngBytes)` 后引用结果的 `URL`，注意复用素材以节省配额。

子频道支持网络图片及本地图片（本地上限设为 10 MiB），频道私信请使用网络图片。频道还可使用 `message.AT`、`qq.GuildEmbed` 和 `qq.Ark`。

### 单聊输入状态与流式输出

```go
ctx.Send(qq.Typing(10))
ctx.Send(qq.Markdown("需要帮助吗？"), qq.Suggest("查看菜单", "继续"))

stream := qq.NewStream(ctx, "append", "markdown")
if r := stream.WritePart("## 回答\n"); r["code"] == "0" {
    stream.Finish("正文", "继续展开")
}
```

`append` 每次传增量，`replace` 传累计正文。首片调用 `WritePart`，后续可继续写入，最后调用 `Finish`。若需要等待生成建议，可在正文结束后调用 `BeginSuggestions()`，再用 `Finish("", "建议一")` 完成。每次返回都应检查 `code`。流式接口直接调用 QQ，未经过 `ctx.Send` 的日志和回复 ID 缓存。

参考 [消息交互](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/overview.html)、[Markdown](https://bot.q.qq.com/wiki/develop/api-v2/server-inter/message/type/markdown.html)、[单聊流式发送](https://bot.q.qq.com/wiki/develop/api-v2/autogen/api/v2_users_user_openid_stream_messages.post.html)。
