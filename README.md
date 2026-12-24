# RosmBot-MUL · 迷迭香 Bot

RosmBot-MUL 是用 Go 编写的多平台机器人框架。Local、OneBot 11 和 QQ 官方机器人共用一套插件接口。插件从 `rosm.Ctx` 读取消息、检查权限，再通过 `ctx.Send` 回复当前会话。

[维护手册](doc/maintenance.md) · [Local](adapter/local/README.md) · [OneBot 11](adapter/ob11/README.md) · [QQ 官方机器人](adapter/qq/README.md) · [插件互调与 MCP 设计](docs/mcp-architecture.md)

## 快速启动

在项目根目录使用 Go 1.26 或更高版本。当前 [main.go](main.go) 已注册 **QQ 和 Local**，OB11 的注册示例保留在注释中。

- **只运行本地网页**时，在 `main.go` 中同时注释 QQ 导入、`qq.LoadConfig` 和 `app.Use(q)` 及其错误处理。保留 Local 和插件导入。
- **同时运行 QQ** 时，首次运行会生成 `config/qq.json`。如果缺少凭证，程序会在启动 Local 前退出。填写 `token.AppId` 和 `token.AppSecret` 后重新启动。

```sh
go run . -nolf
```

打开 [本地网页](http://127.0.0.1:8080)，勾选「@机器人」并发送空消息。启用内置回复插件时，会收到一条昵称回复。端口以 `config/local.json` 和启动日志为准。

## 项目架构

```mermaid
flowchart TD
    Main[main.go] --> Engine[rosm.Engine]
    Engine --> Manager[AdapterManager]
    Manager --> Services[Local / OB11 / QQ Service]
    Services --> Bot[Bot 账号]
    Bot -->|事件转换| Ctx[rosm.Event 与 Ctx]
    Ctx -->|Dispatch| Dispatcher[Dispatcher]
    Registry[Registry 匹配索引] --> Dispatcher
    Dispatcher -->|匹配规则| Handler[插件 Handler]
    Handler -->|ctx.Send| Bot
```

| 目录或入口 | 职责 |
| --- | --- |
| [main.go](main.go) 和 [kanban](kanban/) | 解析启动参数，设置日志，导入插件，选择适配器和框架配置路径 |
| [rosm](rosm/) | `Engine` 管理启动与退出，`Registry` 收集插件，`Dispatcher` 执行匹配，`Ctx` 提供权限、状态、发送和会话 API |
| [adapter](adapter/) | `Service` 管理连接和重连，`Bot` 代表具体账号，负责事件转换和平台 API 调用 |
| [message](message/) | 表示文本、图片、回复和 At 等消息段，提供统一日志展示 |
| [plugins](plugins/) | 提供对话、复读、插件管理和定时任务等功能。`plugins/test` 包含实际运行的 @回复、帮助、撤回、表情和图片插件 |
| [tool](tool/) | 提供房间键编解码、数值转换、限流及网络工具 |
| `config/` 和 `data/` | 分别保存框架与适配器配置，以及插件数据、数据库和日志 |

### 一条消息如何触发插件

适配器把平台事件转换成 `rosm.Event`，通过 `rosm.NewCtx` 创建上下文并调用 `Dispatch()`。普通消息依次经过以下阶段。

```text
Next 会话等待 → OnAllMessage → OnMessage → OnWord → OnCommand → OnRex → OnSurplusMessage
```

规则不通过时继续查找。处理器成功执行且开启阻断时立即结束。普通消息、精确词、指令或正则处理器任一成功执行后，跳过兜底阶段。通知和请求按各自的事件类型分发。细节见 [调度器](rosm/dispatcher.go)。

## 添加一个插件

例如在 `plugins/hello/hello.go` 中注册一个命令，然后在 `main.go` 的导入区加入 `_ "github.com/lianhong2758/RosmBot-MUL/plugins/hello"`，重新构建即可。

```go
package hello

import (
    "github.com/lianhong2758/RosmBot-MUL/message"
    "github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
    p := rosm.Register(rosm.Plugin{Name: "问候", Description: "日常问候"})
    p.OnWord("你好").Description("向机器人打招呼").Handle(func(ctx *rosm.Ctx) {
        ctx.Send(message.Text("你好！"))
    })
}
```

默认 `CmdStar` 包含 `""` 和 `"/"`，上面的插件可以匹配「你好」和「/你好」。更多示例见[维护手册](docs/maintenance.md)。

## 特别鸣谢
[ZeroBot](https://github.com/wdvxdr1123/ZeroBot)提供部分代码借鉴
## 相关地址

- QQ交流群 : 678586912

- Github : https://github.com/lianhong2758

- [QQ官方Bot文档](https://bot.q.qq.com/wiki/develop/api-v2/)

- [QQ开放平台](https://q.qq.com)

- [NTQQ-llonebot](https://llonebot.github.io/zh-CN/)
