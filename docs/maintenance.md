# RosmBot-MUL 维护手册

[返回项目首页](../README.md) · [启动入口](../main.go) · [引擎](../rosm/engine.go) · [事件调度](../rosm/dispatcher.go)

## 1. 启动、构建和退出

从项目根目录运行命令。相对路径以进程工作目录为基准。使用服务管理器部署时，将工作目录设为包含 `config` 和 `data` 的目录，避免误读一套新配置。

```sh
go build ./...
go vet ./...
go build -o RosmBot-MUL.exe .
```

最后一条命令用于生成 Windows 可执行文件。启动横幅显示 `kanban.Version`，默认值为 `v0.1`。可用 `make build VERSION=v0.2`、`run.bat v0.2` 或以下命令覆盖版本号。

```sh
go build -ldflags "-X github.com/lianhong2758/RosmBot-MUL/kanban.Version=v0.2" -o RosmBot-MUL.exe .
```

在 Linux 上可使用 `go build -o RosmBot-MUL .`。仓库的 `run.bat` 会修改 Go 代理并执行 `go mod tidy`，仅构建时可直接使用上述命令。

| 参数 | 用法 |
| --- | --- |
| `-d` | 开启调试日志，查看匹配规则是否通过和处理器耗时 |
| `-lf data/log/bot.log` | 指定本次日志文件，默认路径为 `data/log/` 下的时间戳文件 |
| `-nolf` | 本次运行只输出控制台日志 |

启动时，Go 先加载导入的插件并调用其 `init()`。入口调用 `kanban.Init()` 后配置 `rosm.Default`，再通过 `app.Use` 注册服务。`app.Run(shutdown)` 读取框架和插件配置、建立匹配索引、打开数据库并建表，完成插件启动钩子后才启动适配器。

按 Ctrl+C 或发送 SIGTERM 触发退出。引擎取消等待中的会话、关闭适配器、等待已进入的处理器返回，再逆序执行插件关闭钩子并关闭数据库。启动失败时会回滚已启动的服务。处理器中的长任务应监听 `ctx.Done()`，外部请求应设置超时，避免退出时长时间等待。

## 2. 配置和数据

| 路径 | 维护要点 |
| --- | --- |
| `config/rosm.json` | 由 `main.go` 的 `app.ConfigPath` 指定。可传绝对或相对路径。留空时沿用内存配置。`BotName` 控制昵称唤醒，`CmdStar` 控制精确命令前缀 |
| `config/local.json` | `address` 只允许回环 IP。端口占用时修改端口并重启 |
| `config/qq.json` | 配置 AppId、AppSecret、订阅位和主人 ID。缺少凭证时入口会提前返回 |
| `config/ob11.json` | 仅在启用 OB11 后加载。检查连接方向、地址和 Token |
| `data/regulate/settings.db` | 默认共享库。`plugin_switch` 存开关，`plugin_data` 存业务数据，两表均按插件名隔离。 |
| `data/time/tasks.db` | 定时任务及命令数据。维护房间键时保留既有 80 字节键的读取能力 |
| `data/chatgpt/` | `config.json` 保存默认模型、密钥和工具配置，房间设置、预设与模型列表保存在共享库。详见 [ChatGPT 配置](../plugins/chatgpt/README.md)。工具接入见 [MCP 设计](../docs/mcp-architecture.md) |

更新前先停止进程，备份当前二进制、`config/` 和 `data/`。同时备份自定义的框架配置文件。升级后先检查日志和插件开关，再检查定时任务。需要回滚时先停机，再恢复对应版本的程序和数据。不要提交密钥、真实聊天日志、用户标识或数据库。共享日志前可将 `LogMessageContent` 设为 `false`，并另行遮盖账号信息。

## 3. 接入与排查适配器

入口目前同时加载 QQ 和 Local。增删平台时同步调整导入、构造和 `app.Use`，保留一次 `app.Run(shutdown)`。启动和关闭由引擎负责，不要另外启动同一服务。独立运行服务时，`Start()` 返回成功只说明服务已启动，网关账号仍可能处在连接阶段。

- [Local](../adapter/local/README.md) 的页面资源随程序嵌入。修改 `adapter/local/web/` 后重新构建。只做本地排查时可按首页步骤临时停用 QQ。
- [OB11](../adapter/ob11/README.md) 的 `WS` 主动连接，`WSS` 接受反向连接。重连后重新获取当前账号对象，避免继续使用已断开的连接。
- [QQ](../adapter/qq/README.md) 的群和单聊订阅位为 `25`。只收到 @ 消息时，请群主检查机器人可获取的群消息范围。`GROUP_MESSAGE_CREATE` 对应全量群消息，`GROUP_AT_MESSAGE_CREATE` 对应群 @。群聊主人检查使用完整的群成员 OpenID，日志中括号前的末尾八位只用于显示。

新增适配器时，服务实现 `rosm.Adapter` 的 `Start/Close`，账号实现 `rosm.Bot`。使用 `rosm.Binding` 传递所属引擎。连接可用时调用 `adapter.RegisterBot`，断开时调用 `adapter.Delete`。外部事件走 `ctx.Dispatch()`，定时任务等内部重放走 `ctx.RunWord()`，避免重复记录收件日志。

## 4. 维护插件

用 `rosm.Register(rosm.Plugin{...})` 声明插件，返回的 `*rosm.PluginNode` 负责注册指令、管理配置与生命周期。导入时只做注册。用 `OnStart` 打开资源，`OnClose` 释放资源。初始化后注册表被冻结，新增插件应重新构建并启动。

### 插件配置

`Plugin.Config` 接受带默认值的非空结构体指针。引擎在 `OnStart` 前读取 `data/<DataFolder>/config.json`，缺少文件时写入默认值。省略 `DataFolder` 时不创建插件目录，`p.Folder()` 返回空字符串。使用 `Config` 或独立 `SettingsDB` 时须显式指定 `DataFolder`，此时 `p.Folder()` 返回带尾部分隔符的路径。

- `p.LoadConfig()` 把文件字段合并到当前配置。解析失败时保留原值。`p.SaveConfig()` 先写临时文件，再替换配置。两者都返回错误，并发读写时由插件持锁。
- `data/echo/config.json` 管理 `Font` 和 `Width`，默认宽度为 850。`data/time/config.json` 的 `AskTimeoutSeconds` 默认 60 秒。`data/图片/config.json` 统一配置 `Referer` 和 `Sources`，别名共用同一来源。修改后重启生效。
- ChatGPT 仅对最终 AI 回答尝试 Markdown 绘图。配置提示、控制消息、工具确认和错误信息直接发送纯文本。`ctx.SendMarkdownImage` 调用 `echo.draw.mdnf`，返回 PNG 字节。消息绘制禁用嵌入图片加载，绘制或发送失败则回退到文本。Token 统计仅附在绘图中。

### 插件数据库

注册后可保存 `db := en.DB()`，在 `OnStart` 或消息处理器中读写。`en.DB()` 始终使用共享库，插件开关也统一保存在共享库。值按 JSON 存储，支持结构体、切片、map 和基本类型。

```go
db := en.DB()
room := db.Room(ctx)
model := rosm.GetOr(room, "model", "default")
if err := room.Set("model", model); err != nil {
    return err
}
coins, err := db.User(ctx).Incr("coins", 1)
```

| 入口 | 作用域 |
| --- | --- |
| `db` | 当前插件全局，所有平台和账号共享 |
| `db.Room(ctx)` | 当前群或频道，私聊按用户区分 |
| `db.User(ctx)` | 同一平台的用户，跨房间 |
| `db.Session(ctx)` | 当前房间的当前用户 |

`config/rosm.json` 中 `DBSeparateByBot` 默认为 `false`，同平台机器人共享相同身份键的数据。设为 `true` 后，三个作用域和插件开关按机器人账号隔离。切换后重启生效，独立和共享模式使用不同键，不自动合并。该选项不改变消息等待、对话内存或权限。旧版按插件名建的表不再读取。

- `rosm.Get[T](db, key)` 和 `db.Get(key, &v)` 在缺失时返回 `sql.ErrNoRows`。`db.Load(key, &v)` 在缺失时保留默认值。`rosm.GetOr` 在任意读取错误时返回默认值。`db.Delete(key)` 仅删除当前作用域的业务值。
- `rosm.Update(room, "settings", func(r *Settings) { r.Model = model })` 原子读改写，缺失时从零值开始。`rosm.UpdateE` 的回调可返回错误取消修改。
- 多键操作用 `db.Transaction(func(tx rosm.Store) error { ... })`。回调内只使用 `tx` 和 `tx.Room(ctx)` 等派生句柄操作同一个库，避免单连接等待自身。回调返回错误或发生 panic 时回滚。
- `ctx.SetPluginEnabled(name, enabled)` 修改当前房间的插件开关。引擎启动时载入开关，写入成功后更新内存缓存。直接改库需重启才能刷新缓存。

### 额外数据库

需要自定义表时，同时指定 `DataFolder` 和 `SettingsDB`。引擎在 `OnStart` 前打开额外文件，默认不创建任何业务表。`en.Mydb()` 返回标准 `*sql.DB`，未配置时返回 `nil`。引擎在 `OnClose` 之后关闭连接，插件无需自行关闭。各插件的额外库使用各自的文件路径。

```go
var en = rosm.Register(rosm.Plugin{
    Name: "签到", DataFolder: "sign", SettingsDB: "sign.db",
})
var settings = en.DB() // data/regulate/settings.db
var points rosm.Store

func init() {
    en.OnStart(func() error {
        raw := en.Mydb() // data/sign/sign.db
        if _, err := raw.Exec("CREATE TABLE IF NOT EXISTS logs(id INTEGER PRIMARY KEY, note TEXT)"); err != nil {
            return err
        }
        var err error
        points, err = en.CreateStore("points")
        return err
    })
}
```

- 自定义表用 `en.Mydb().Exec`、`Query`、`BeginTx` 等方法，自行决定字段、索引和账号隔离方式。定时消息插件的 `tasks.db` 使用这种方式。
- `en.CreateStore("points")` 在额外库创建或打开标准表，支持 `points.User(ctx).Incr("coins", 1)`、`rosm.Get[T]`、`rosm.Update` 和 `Transaction` 等共享库接口，遵循 `DBSeparateByBot`。按需创建多张表，表名应与自定义表分开。
- 同名键在不同文件、不同表中互相独立。一个事务只覆盖当前连接，不能跨库提交。调整 `SettingsDB` 不会自动搬移已有数据。

### 匹配与帮助

- `OnWord` 通过字典精确查找，同一关键词保留最后注册的处理器。正则和事件在各自阶段按优先级从小到大执行，优先级相同时保留注册顺序。
- `OnMessage`、`OnWord`、`OnCommand`、`OnRex` 默认阻断。需要继续匹配时使用 `Block(false)`。只允许主人使用的指令加 `Require(rosm.Master)`。
- 使用 `ctx.Send(message.Text("收到"))` 回复。`ctx.SendCustom` 用于平台特有请求。返回值中 `code` 为 `"0"` 表示成功，`id` 为平台消息 ID。跨房间发送时创建新上下文，避免修改原始事件。

- `OnCommand` 按 `CmdStar` 建立独立索引，位于 `OnWord` 之后、`OnRex` 之前。`ctx.Keyword` 包含前缀，`ctx.Arg(0)` 保留全文，`ctx.Arg(1)` 起按空白分词。需要保留正文空格、换行或支持无空格参数时，使用 `OnRex` 匹配原始消息，正则不会自动处理 `CmdStar` 前缀。
- `Usage` 和 `Description` 提供参数说明和功能描述。`p.Commands()` 返回帮助快照，供 `用法` 使用。`help` 展示插件名称、当前会话的启用状态和 `Plugin.Description`，缺少简介时显示“暂无介绍”。`Usage(用法...)` 继承 `Require` 的权限。`UsageFor(权限, 用法...)` 仅指定展示分组，不改变实际权限。两者都可重复调用，`Description()` 说明最近追加的一条用法，多参数时只说明最后一条。没有声明用法时，它说明命令本身。`Hidden()` 从自动帮助和纠错中隐藏指令，权限仍需单独设置。
- 使用 `Private()`、`Group()`、`AtMe()`、`NoAt()`、`AtCount(n)` 简化条件。`Priority(n)` 设置事件和正则优先级。

### 指令纠错与权限提示

`OnWord` 和 `OnCommand` 自动提供纠错候选。正则指令通过 `Suggest` 列出实际支持的指令名，保留前缀，省略参数。

```go
en.OnCommand("设置模型").
    Require(rosm.Master).
    NoAt().
    Usage("<模型名> [思考等级]").
    Description("设置当前房间的模型").
    Handle(setModel)
```

- `Require` 支持 `rosm.Master`、`rosm.Administrator` 和 `rosm.Owner`。指令匹配但权限不足时，框架说明所需权限。旧的 `SetRule(rosm.OnlyMaster())` 仍静默过滤。
- `Guard` 只放无副作用的条件，纠错时也会检查。带 `SetRule` 或 `Limit` 的指令不参与纠错，避免触发业务操作或消耗额度。
- 未被处理的入站消息最多收到三个可用指令名，需用户重新发送。无前缀时仅在私聊、唤醒机器人或本地适配器中匹配至少三个字符的指令。`//` 消息和 `RunWord` 重放不触发纠错。

### 事件与参数

通过 `ctx.Text`、`ctx.Message`、`ctx.User.ID`、`ctx.MessageID`、`ctx.GroupID`、`ctx.GuildID` 读取事件。引用 ID 和随事件提供的消息段分别为 `ctx.ReplyMessageID` 和 `ctx.ReplyMessage`，按需获取引用正文用 `ctx.GetReplyText()`。适配器用 `rosm.NewCtx(bot, event)` 创建上下文，收到消息时调用 `ctx.Dispatch()`。内部重放用 `ctx.RunWord()`。

正则匹配的 `ctx.Arg(0)` 是完整匹配，捕获组从 1 开始。`ctx.Arg`、ArgInt、ArgInt64、ArgFloat64 和 ArgBool 在越界或转换失败时返回零值。若需要区分非法输入和数字零，请自行解析原字符串。

权限判断使用 `ctx.IsMaster()`、`ctx.IsOwner()`、`ctx.IsAdmin()` 和 `ctx.IsReply()`，群主和管理员判断包含更高权限。`ctx.IsGroup()` 用于区分普通群聊。

临时数据使用 `ctx.Set(key, value)`、`ctx.Get(key)`、`ctx.Delete(key)` 或 `rosm.GetState[T](ctx, key)`。原始事件使用 `rosm.RawEvent[T](ctx)`。每次分发使用独立的上下文，避免复制已使用的 Ctx。

### At 占位符

OB11 提取回复 ID 并跳过前导空白后，只识别一次开头的机器人 At 或已配置的机器人昵称。该前缀设置 `ctx.IsAtMe`，不占用 `ctx.AtList`。OB11 私聊使用 `ctx.IsPrivate` 判断，普通私聊不会自动满足 OnlyAtMe。

正文每个 At 按出现顺序生成一个 [at]，对应 `ctx.AtList` 中的一个目标。重复目标和正文里的机器人均保留。`ctx.At(0)` 取第一个目标，越界返回空字符串。全体成员的目标是 "all"，仅允许单个用户时需明确排除。普通文本中的 [at] 会转义。匹配时保留正文中的空白，正则可使用 \s* 处理平台插入的空格。

```go
en.OnRex(`^查询\s*\[at\]\s*$`).AtCount(1).Handle(func(ctx *rosm.Ctx) {
    uid := ctx.At(0)
    if uid == "all" || uid == "" { return }
    ctx.Send(message.Text("用户 ID：", uid))
})
```

OnlyAt() 要求至少一个正文目标，OnlyAtN(n) 要求恰好 n 个，NoAtForOther() 要求没有正文目标。其他适配器可将 At 转换成 message.AT(id)，然后使用 rosm.StripBotPrefix 和 rosm.MatchText 生成一致的匹配文本和目标列表。

### 多轮交互

ctx.SessionKey() 区分平台、机器人、频道、房间、私聊和用户。ctx.RoomKey() 可用于群共享状态，ctx.UserKey() 可用于跨房间的用户状态。对应的 SameSession、SameRoom、SameUser 方法返回规则。

```go
en.OnWord("确认昵称").Handle(func(ctx *rosm.Ctx) {
    reply, err := ctx.Ask("请输入昵称", 30*time.Second)
    if err != nil { return }
    ok, err := ctx.Confirm("确认使用该昵称？请回复是或否", 30*time.Second)
    if err == nil && ok {
        ctx.Send(message.Text("昵称已确认：", reply.Text))
    }
})
```

WaitNext、Ask 和 Confirm 默认只消费同一会话的下一条匹配消息。WaitNext 和 Ask 可附加规则。Confirm 会跳过无法识别的回复。通过 ctx.WithContext(parent) 创建带取消信号的新上下文，事件数据只读共享，临时状态及匹配结果独立。发送本身是同步操作，等待超时无法中断正在执行的底层发送。

## 5. 发布前人工核查

1. 在干净工作目录构建并执行 `go vet ./...`。检查版本差异，确认没有包含密钥或运行数据。
2. 启动 Local，分别发送昵称、单独 @ 和带正文的指令。确认只有单独唤醒触发 @回复，普通命令进入正确插件。
3. 切换主人与普通用户，验证受限指令。进行多轮交互时切换到另一个房间，确认不会串话。
4. 对实际启用的平台检查连接、收件、发送及断线恢复。收到消息但没有回复时，先查 `-d` 日志里的插件名和规则结果，再查插件开关、权限与平台返回码。
5. 正常退出并重启，确认端口已释放、插件状态保留、定时任务没有重复执行。
