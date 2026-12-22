# OneBot 11 适配器

配置仍使用 `types`。`WS` 主动连接 OneBot 服务，`WSS` 在本地监听并接受反向连接。连接方向与 URL 的加密协议分开设置。

## 启动

在 main.go 导入 adapter/ob11，保留现有的 rosm.RosmInit() 与 go rosm.Listen()，然后启用以下代码。仓库默认只启动 Local。

```go
service, err := ob11.NewConfig("ob11.json")
if err != nil { logrus.Fatal(err) }
if err := service.Start(); err != nil { logrus.Fatal(err) }
defer service.Close()
```

旧的单返回值 NewConfig 和 rosm.Boter(config) 需要迁移。Start 启动后台连接或监听。也可单独使用阻塞的 Run，两者选一个。Close 可以重复调用。service.Connected() 检查是否有在线账号，service.Bot(id) 按账号获取当前实例。断线后要重新获取实例，旧上下文不会改用新连接。

## config/ob11.json

```json
{
  "types": "WS",
  "url": "ws://127.0.0.1:6700",
  "access_token": "",
  "master_id": [],
  "api_timeout": 15,
  "handshake_timeout": 10,
  "reconnect_interval": 3
}
```

- 所有时间单位为秒。WS 支持 ws:// 和 wss://，断线后重试间隔逐次翻倍，最高 30 秒。握手成功后恢复初始间隔。
- 反向监听可改为 `"types": "WSS"` 和 `"url": "ws://127.0.0.1:8081/onebot"`。监听器本身只提供明文 WS，需要 TLS 时可在前置代理终止 TLS。
- WSS 支持 Authorization Bearer 和 access_token 查询参数，推荐使用请求头。令牌为空时不校验，非本机接入应设置独立令牌。不要将真实令牌提交到仓库。
- 握手首帧必须含有效 self_id。可同时接入多个账号。同一服务内相同账号由新连接替换旧连接。master_id 仍按字符串填写，未配置时没有默认主人。

## 插件与事件

ctx.Send、ob11.DeleteMessage 和原有包级 API 可以继续使用。需要错误处理时用 ob11.Call(ctx, action, params)，需要解码 data 时使用 ob11.CallAs[T]。单次调用受 ctx.Context() 和 api_timeout 共同约束。断开连接会取消该连接的上下文，任务应主动响应取消。

消息事件走 ctx.Dispatch()，通知和请求分别交给 RunEvent。message_sent 不再参与指令匹配。入站 At 使用统一 uid 字段，出站转换为 qq。私聊优先读取 ctx.User.ID，保留旧负数房间号兼容。频道暂不支持合并转发。

## 测试

在项目根目录执行 `go test -race ./adapter/ob11`。测试使用本机临时端口，不需要真实账号。
