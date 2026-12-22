package echo

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	//插件注册
	en := rosm.Register(&rosm.PluginData{ //插件英文索引
		Name: "复读", //中文插件名
		Help: "- 复读..." +
			"- 用markdown渲染",
		DataFolder: "echo",
	})
	en.OnRex(`^复读([\s\S]*)`).SetBlock(true).SetRule(func(ctx *rosm.Ctx) bool { return true }, rosm.OnlyMaster()).Handle(func(ctx *rosm.Ctx) { //正则的触发方式
		ctx.Send(message.Text(ctx.Being.ResultWord[1])) //发送文字信息
	})
	en.OnRex("^复纯(.*)").Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Image("url://" + ctx.Being.ResultWord[1]))
	})
	en.OnRex(`^解析([\s\S]*)$`).Handle(func(ctx *rosm.Ctx) {
		m := ctx.Bot.BotSendCustom(ctx, ctx.Being.ResultWord[1])
		if m["code"] != "0" {
			ctx.Send(message.Text("发送失败: ", m["state"]))
		}
	})
	en.OnRex(`^用markdown渲染([\s\S]+)$`).Handle(func(ctx *rosm.Ctx) {
		r, err := rosm.CallFunc("echo.draw.md", ctx.Being.ResultWord[1])
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Image("file://" + r[0].(string)))
	})
}
