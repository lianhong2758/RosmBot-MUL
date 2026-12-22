# 插件互调与 ChatGPT MCP 架构方案

日期：2026-11-28。本文记录架构方案、落地接口、迁移范围和使用方式。

## 1. 目标和边界

- 插件之间通过进程内函数注册表互相调用，业务输入固定为 `[]string`，结果为 `[]any`，错误单独返回。
- 内部互调不使用 MCP，不经过网络或消息匹配器，实现在 `rosm/plugin_call.go` 一个文件内。
- `plugins/public` 的字体、绘图、钱包功能通过该接口公开，已有消费者全部迁移。
- ChatGPT 通过工具调用循环访问本地插件和外部 MCP 服务。
- 标准 MCP 只用于外部服务；首版实现 Tools，不实现 Resources/Prompts 的发现接口，也不将机器人作为 MCP Server 对外发布。

## 2. 数据流和依赖

```mermaid
flowchart TD
    A[机器人消息] --> B[ChatGPT 会话与工具循环]
    B <--> L[兼容 Chat Completions 的模型服务]
    B --> C[工具目录与显式路由表]
    C --> D[本地参数与权限适配]
    D --> E[rosm.CallFunc]
    E --> F[public / 其他插件公开函数]
    G[普通 Go 插件代码] --> E
    C --> H[MCP Go SDK 客户端]
    H --> I[stdio MCP 服务]
    H --> J[Streamable HTTP MCP 服务]
```

`rosm` 不导入插件或 MCP SDK；公共功能仅依赖框架。插件之间无需相互导入实现包。ChatGPT 负责模型协议、工具描述、白名单、消息权限、参数转换和结果序列化。

## 3. 内部接口

```go
type PluginFunc func([]string) ([]any, error)

func RegisterFunc(name string, fn PluginFunc) error
func CallFunc(name string, args []string) ([]any, error)
```

名称建议采用 `plugin.feature.action`。空名称、空函数、重复注册会返回错误。未注册调用返回错误，函数 panic 转为错误。注册表使用读写锁，执行函数前释放锁，因此可以嵌套调用；传入参数数组会复制，避免被处理函数修改调用方的切片。

核心接口只面向可信 Go 代码，不执行消息权限检查。开发者自行处理返回值长度和类型。注册一般发生在 `init()`，跨插件调用应放到运行阶段，避免依赖包初始化顺序。

示例：

```go
func init() {
    err := rosm.RegisterFunc("demo.echo", func(args []string) ([]any, error) {
        if len(args) != 1 {
            return nil, fmt.Errorf("expected [text]")
        }
        return []any{args[0], len(args[0])}, nil
    })
    if err != nil { panic(err) }
}

// 任意插件运行期间：
values, err := rosm.CallFunc("demo.echo", []string{"hello"})
// 成功结果：[]any{"hello", 5}
```

数组表示多个返回值；一个列表结果应作为一个元素返回，例如 `[]any{wallets}`。内部可返回任意 Go 类型；向模型传递时仅接受能转换为 JSON 的值，以及单独处理的图片字节。

## 4. public 迁移

目录保留 `plugins/public`，Go 包名仍为 `walle`。`functions.go` 注册能力；原有绘图函数和字体常量保留为包内实现兼容入口，其他插件已全部通过注册表访问。

| 函数名称 | 输入 | 成功结果 |
| --- | --- | --- |
| `public.font.get` | `[fontName]` | `[字体路径 string]` |
| `public.draw.pic` | `[text, fontName]` | `[图片 []byte]` |
| `public.draw.shake` | `[text, fontName]` | `[GIF []byte]` |
| `public.wallet.get` | `[uid]` | `[余额 int]`，无记录时为 0 |
| `public.wallet.add` | `[uid, delta]` | `[]`，delta 为带符号十进制整数 |
| `public.wallet.list` | `[asc或desc, uid1, uid2, ...]` | `[[]map[string]any]`，记录字段为 `uid`、`money` |

字体名称：`regular`、`bold`、`sakura`、`consolas`、`syumatu`、`nisi`、`violet`、`glow`、`impact`、`hachimarupop`、`maoken`。`dir` 返回字体目录，不能作为绘图字体。

文字渲染最多 4000 字符；画布边长最多 8192、总像素最多 400 万，超限返回错误。字体仍需放置在原有 `data/font/` 目录。

迁移文件：

- `plugins/score/sign_in.go`：钱包增减和余额查询。
- `plugins/score/draw.go`：按名称获取字体。
- `plugins/test/help.go`、`echo.go`：帮助图片、Markdown 字体、文字图片和 GIF。
- `plugins/phi/phi.go`、`draw.go`、`path.go`：移除初始化阶段字体读取，改为绘图时获取。
- `main.go`：显式空导入 `plugins/public`，即使消费者不再导入 public，也能完成注册。

钱包数据继续使用 `data/wallet/wallet.db` 和原表结构。查询使用绑定参数，余额增减使用单条 SQLite UPSERT，避免并发读取后覆盖。

## 5. ChatGPT 工具层

文件职责：

| 文件 | 职责 |
| --- | --- |
| `main.go` | 消息入口、预设、会话缓存和请求期限 |
| `chatgpt.go` | Chat Completions 请求、响应及工具消息结构 |
| `config.go` | 向后兼容的配置、默认上限和配置快照 |
| `agent.go` | 多轮模型请求、执行工具、错误回传、token 累计 |
| `tools.go` | 工具声明、名称映射、路由、参数和结果转换 |
| `local_tools.go` | 本地工具描述和权限、身份绑定 |
| `mcp.go` | 外部连接、工具分页、目录缓存、调用和关闭 |
| `mcp_process_*.go` | stdio 子进程的平台处理，Windows 隐藏窗口 |

流程为：模型请求 → assistant 工具调用消息 → 执行各工具 → 各自携带 `tool_call_id` 的 tool 消息 → 再请求模型 → 最终文本。多次模型请求的用量累计。达到轮数或调用次数上限后，额外请求一次 `tool_choice=none` 的最终答复；模型仍要求工具时返回错误，不继续执行。

内部函数签名没有 `context.Context`，本地函数同步执行；调用期限在执行前后检查，不能强制中断正在运行的 Go 函数。公开给模型的本地功能应自行保证有限执行时间；MCP 网络调用支持上下文取消。

完整工具历史仅在本轮成功结束后写入缓存。会话键包含平台、Bot ID、房间和用户，并通过固定数量的锁串行处理同一会话。原有重置、预设和主人设置 API Key 指令继续可用。

### 5.1 本地参数和权限

所有本地模型工具统一接收：

```json
{"args":["参数1","参数2"]}
```

适配器校验字符串数组，拒绝缺失字段、null、其他字段和额外 JSON 值，然后调用 `rosm.CallFunc`。

`public.wallet.get` 的模型参数特意设为 `{"args":[]}`：适配层从当前真实消息绑定用户 ID，模型不能指定另一个用户。Go 代码直接调用该函数时仍传 `[uid]`。

默认只向模型开放余额查询、静态图片、抖动图片。钱包修改和多人钱包列表默认不在白名单内；即使配置开放，也要求机器人主人权限。其他插件工具通过 `LocalTool.Plugin` 关联 `PluginData.Name`，在生成目录及实际执行时检查目标插件的启用状态。

### 5.2 让其他插件供 ChatGPT 调用

先注册业务函数，再在插件 `init()` 中提供模型说明；此时只登记元数据，不调用目标函数：

```go
if err := chatgpt.RegisterLocalTool(chatgpt.LocalTool{
    Name: "demo.echo",
    Description: "重复给定文字并返回字节数。args=[文字]。",
    Plugin: en.Name, // en 是 rosm.Register 的返回值
    MasterOnly: false,
}); err != nil { panic(err) }
```

再将 `demo.echo` 加入 `Tools.LocalAllow`，并在入口导入该插件。需要绑定身份或额外校验时，通过 `Prepare func(*rosm.Ctx, []string) ([]string, error)` 处理。public 是共享基础能力，没有独立消息插件归属，因此其 `Plugin` 留空。

现有消息 Handler 不会自动转换为工具。需要被调用的业务逻辑应抽成 `PluginFunc`，消息处理和模型调用共同复用它。

### 5.3 结果

普通返回值编码为 JSON 数组；本地顶层 `[]byte` 若能识别为图片，以及 MCP 图片内容块，会发送到当前机器人会话，向模型返回图片发送状态。首版不追加图片作为模型视觉输入。

MCP 文本、结构化结果、资源链接、内嵌资源和音频等非图片内容保留在 JSON 结果里；不额外下载资源。MCP 的 `isError` 保留，执行错误也作为 tool 消息返回模型，以便其调整下一步。

## 6. MCP 客户端

使用 `github.com/modelcontextprotocol/go-sdk/mcp v1.3.1`，兼容本项目 `go 1.24.0`。较新 SDK 要求更高版本的 Go，因此本次固定依赖版本。

- 支持 `stdio` 与 `streamable_http`；首轮需要工具时懒连接，不在 `init()` 中发起网络连接。
- 每个服务复用一个连接；工具发现自动遍历 SDK 分页，缓存一分钟，收到工具列表变更通知后提前刷新。
- 模型侧工具名称包含来源、服务名、原始工具名的清洗值和稳定摘要，长度不超过 64，完整路由由表保存。
- 远端 `inputSchema` 原样用于模型声明，参数对象原样用于 MCP 调用，不转换成 `[]string`。
- 连接/发现和执行分别使用请求期限；同一服务排队等待也能取消。取消某轮发现请求不会杀死已经建立的 stdio 服务。
- HTTP 不允许跨源重定向，避免配置的认证头被转发到另一个服务。
- 失败连接在后续请求中重建，不自动重放失败工具调用，避免重复执行远端写操作。
- `main.go` 处理 Ctrl+C/SIGTERM，退出时调用 `chatgpt.CloseMCP()` 关闭连接和子进程。

## 7. 配置

运行配置仍为 `data/chatgpt/config.json`。完整基础示例见 [chatgpt.config.example.json](chatgpt.config.example.json)。既有文件不会被本次改造覆盖；缺少新字段时沿用默认值。配置修改后重启生效，API Key 仍可用原有主人指令修改。

`ProxyURL` 现在实际用于模型请求，填写包含 `/v1/` 的 API 基址；`Mode` 指定支持 function tools 的模型。旧第三方代理若不支持工具字段，可设 `Tools.Enabled=false` 保持文本聊天。

| 字段 | 默认行为 |
| --- | --- |
| `Tools.Enabled` | true，控制本地和外部工具总开关 |
| `Tools.LocalAllow` | 余额查询、文字图片、抖动图片；空数组不开放本地工具 |
| `Tools.MaxRounds` | 最多 8 轮工具执行，另有最终文本请求 |
| `Tools.MaxCalls` | 每轮对话最多尝试 32 个工具调用 |
| `Tools.CallTimeoutSeconds` | 外部连接、发现、工具执行期限 30 秒 |
| `Tools.TurnTimeoutSeconds` | 整轮对话期限 180 秒 |
| `MCPServers` | 默认空数组，不连接任何外部服务 |

内部固定签名没有 `context.Context`，因此同步 Go 函数不能被框架强制中止；本地期限只在调用前后检查。公开函数应保证自身执行有界。等待同一个 MCP 服务的并发请求会串行执行。

将所需对象加入 `MCPServers`。HTTP 示例：

```json
{
  "Name": "weather",
  "Transport": "streamable_http",
  "URL": "http://127.0.0.1:8000/mcp",
  "Headers": {"Authorization": "Bearer ${WEATHER_MCP_TOKEN}"},
  "AllowedTools": ["forecast"],
  "MasterOnly": false
}
```

stdio 示例：

```json
{
  "Name": "local-service",
  "Transport": "stdio",
  "Command": "python",
  "Args": ["D:/services/example_mcp.py"],
  "Dir": "D:/services",
  "Env": {"SERVICE_TOKEN": "${SERVICE_TOKEN}"},
  "AllowedTools": ["search"],
  "MasterOnly": true
}
```

服务名必须非空且唯一。`AllowedTools` 为空或省略时开放该配置服务发现的全部工具；`MasterOnly=true` 则只向机器人主人开放。Headers、Env 和 URL 支持操作系统环境变量展开。stdio 直接执行命令及参数，不经过 shell，Windows 的 `.cmd`/`.bat` 工具需要由配置显式指定相应解释器。

## 8. 实施阶段和验证

1. 新增注册表，迁移 public 与 score/test/phi 调用方。
2. 扩展模型消息结构，增加本地工具适配和多轮执行。
3. 接入 SDK、stdio/HTTP、分页、缓存、超时重连和退出清理。
4. 完成权限、身份绑定、会话隔离、旧配置兼容及回归验证。

构建沿用项目原有 Makefile 的链接参数：

```powershell
go build -ldflags=-checklinkname=0 ./...
go vet ./...
./scripts/test-plugin-tools.ps1
./scripts/test-plugin-tools.ps1 -Race
```

测试脚本将测试程序编译后放到独立临时工作目录运行，避免包初始化读写真实机器人数据。测试使用本地模拟模型 API、真实 SDK 的临时 HTTP/stdio MCP 服务以及临时钱包数据库，不需要真实 API Key 或外部服务。

覆盖注册冲突/未知函数/panic、嵌套和并发调用、钱包绑定参数和并发增减、JPEG/GIF、模型工具声明/历史/错误/调用上限、参数及身份校验、MCP 分页/连接复用/isError/超时/重连/子进程环境和关闭。

为使自动测试和非交互启动正常运行，命令行解析从 `kanban.init()` 移到入口调用的 `kanban.Init()`；Windows 控制台设置在输出重定向时使用普通日志格式，不再 panic。既有 `-d`、`-lf`、`-nolf` 参数保留。

本次验证环境：Windows/amd64、Go 1.27.3。全项目构建、`go vet ./...`、隔离测试及 `-Race` 检测已通过。验证覆盖本地模拟模型和 MCP 服务，未使用真实模型账户或部署者的外部 MCP 服务。
