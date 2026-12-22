## RosmBot_MUL(迷迭香Bot)
RosmBot-MUL是一个多平台bot,未来将实现一个插件多平台接入使用,本项目由golang编写


## 命令行参数
> `[]`代表是可选参数
```bash
RosmBot-Mul [-d] [-lf path] [-nolf]
```
- **-d**: debug模式
- **-lf data/log/test.txt**: 自定义本次的日志存储位置
- **-nolf**: 本次不保存日志

## 使用方法

直接运行
```
	进入main.go
	注释或取消注释掉需要的平台或插件
	运行run.bat
```
之后运行即可

## 本地网页测试

启动后打开 [http://127.0.0.1:8080](http://127.0.0.1:8080)，即可在浏览器切换用户和房间，测试插件的文字、图片及延迟回复。首次运行自动创建 `config/local.json`；配置和用法见 [本地适配器说明](adapter/local/README.md)。

## 部署方法

- ~~[mys部署]~~
- [qq官方bot部署]( server/qq/README.md)
- [ob11协议部署]( server/ob11/README.md)

## 插件互调与 MCP

内部 `[]string -> []any` 调用接口、ChatGPT 本地工具及外部 MCP 配置见 [架构与使用说明](docs/mcp-architecture.md)，配置模板见 [ChatGPT 配置示例](docs/chatgpt.config.example.json)。

## 插件编写教程

1注册插件
```
func init() {
	en := c.Register("chat", &c.PluginData{//第一个参数是插件名,用于区分插件
		DefaultOff: false,    //是否默认禁用本插件
		Name:       "@回复",    //插件名,用于help
		Help:       "- @机器人", //帮助信息,用于help
		//DataFolder: "chat",				   //可选,创建插件的数据文件夹,不需要数据存储则不需要填写
		//Config: map[string]string{"1": "1"},//可选,配置每个插件独立的config,传入带有默认值的结构体指针即可
	})
	//这里是匹配词------这里设置是否阻断继续匹配
	//还有.SetRule()设置指令初始化函数
    //MUL()设置插件专用的平台,一般在插件调用了对应平台的server包后填写
	//完全词匹配,因为前缀config默认为[]string{"/",""},所以这里可以匹配 "" 或者 "/"
	en.OnWord("").SetBlock(true).SetRule(rosm.OnlyAtMe()).Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Text(rosm.GetRandBotName(), "不在呢~"))
	})
	//除此之外还有别的匹配方法
	//匹配正则
	en.OnRex(`^/你好`).Handle(func(ctx *rosm.Ctx) {})
	//匹配事件rosm.FriendRecall
	en.OnNoticeWithType(rosm.FriendRecall).Handle(func(ctx *rosm.Ctx) {})

}
```
### 2. 事件与参数

通过 ctx.Text、ctx.Message、ctx.User.ID、ctx.MessageID、ctx.GroupID、ctx.GuildID 和 ctx.ReplyID 读取事件。适配器用 rosm.NewCtx(bot, event) 创建上下文，收到消息时调用 ctx.Dispatch()。内部重放用 ctx.RunWord()。

正则匹配的 ctx.Arg(0) 是完整匹配，捕获组从 1 开始。ctx.Arg、ArgInt、ArgInt64、ArgFloat64 和 ArgBool 在越界或转换失败时返回零值。若需要区分非法输入和数字零，请自行解析原字符串。

权限判断使用 ctx.IsMaster()、ctx.IsOwner()、ctx.IsAdmin() 和 ctx.IsReply()，群主和管理员判断包含更高权限。ctx.IsGroup() 用于区分普通群聊。

临时数据使用 ctx.Set(key, value)、ctx.Get(key)、ctx.Delete(key) 或 rosm.GetState[T](ctx, key)。原始事件使用 rosm.RawEvent[T](ctx)。每次分发使用独立的上下文，避免复制已使用的 Ctx。

### At 占位符

OB11 提取回复 ID 并跳过前导空白后，只识别一次开头的机器人 At 或已配置的机器人昵称。该前缀设置 ctx.IsAtMe，不占用 ctx.AtList。OB11 私聊使用 ctx.IsPrivate 判断，普通私聊不会自动满足 OnlyAtMe。

正文每个 At 按出现顺序生成一个 [at]，对应 ctx.AtList 中的一个目标。重复目标和正文里的机器人均保留。ctx.At(0) 取第一个目标，越界返回空字符串。全体成员的目标是 "all"，仅允许单个用户时需明确排除。普通文本中的 [at] 会转义。匹配时保留正文中的空白，正则可使用 \s* 处理平台插入的空格。

~~~go
en.OnRex(`^查询\s*\[at\]\s*$`).SetRule(rosm.OnlyAtN(1)).Handle(func(ctx *rosm.Ctx) {
    uid := ctx.At(0)
    if uid == "all" || uid == "" { return }
    ctx.Send(message.Text("用户 ID：", uid))
})
~~~

OnlyAt() 要求至少一个正文目标，OnlyAtN(n) 要求恰好 n 个，NoAtForOther() 要求没有正文目标。其他适配器可将 At 转换成 message.AT(id)，然后使用 rosm.StripBotPrefix 和 rosm.MatchText 生成一致的匹配文本和目标列表。

### 多轮交互

ctx.SessionKey() 区分平台、机器人、频道、房间、私聊和用户。ctx.RoomKey() 可用于群共享状态，ctx.UserKey() 可用于跨房间的用户状态。对应的 SameSession、SameRoom、SameUser 方法返回规则。

~~~go
en.OnWord("确认昵称").Handle(func(ctx *rosm.Ctx) {
    reply, err := ctx.Ask("请输入昵称", 30*time.Second)
    if err != nil { return }
    ok, err := ctx.Confirm("确认使用该昵称？请回复是或否", 30*time.Second)
    if err == nil && ok {
        ctx.Send(message.Text("昵称已确认：", reply.Text))
    }
})
~~~

WaitNext、Ask 和 Confirm 默认只消费同一会话的下一条匹配消息。WaitNext 和 Ask 可附加规则。Confirm 会跳过无法识别的回复。通过 ctx.WithContext(parent) 创建带取消信号的新上下文，事件数据只读共享，临时状态及匹配结果独立。发送本身是同步操作，等待超时无法中断正在执行的底层发送。

3发送消息
```
1)文本或者图片消息
ctx.Send(xxx)
xxx有很多,可以无限续接,逗号分开
message包里为通用的结构,可以在任意平台使用
其中文本消息用message.Text(any)
byte图片用message.ImageByte(img []byte)
at用message.AT(id string)
reply用message.Reply()
其余看源码学习...
```
4更改发送房间
```
为目标房间创建新上下文，设置对应的 GroupID 和 GuildID，避免修改原事件。
```
5部分接口(可能存在没有及时更新,导致调用出错的情况,如有请反馈)
```
//接口存放在server/平台id/openapi里面,请导入对应的包进行使用
//举例
import	"github.com/lianhong2758/RosmBot-MUL/server/mys"
result, err := mys.GetRoomList(ctx)
```

6启用插件
```
如果编写的插件没有在plugins/test里面,请手动在main.go里面进行导入注册
```
## 特别鸣谢
[ZeroBot](https://github.com/wdvxdr1123/ZeroBot)提供部分代码借鉴
## 相关地址

- QQ交流群 : 678586912

- Github : https://github.com/lianhong2758

- [QQ官方Bot文档](https://bot.q.qq.com/wiki/develop/api-v2/)

- [QQ开放平台](https://q.qq.com)

- [NTQQ-llonebot](https://llonebot.github.io/zh-CN/)
