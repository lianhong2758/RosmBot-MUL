package echo

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	//插件注册
	en := rosm.Register(&rosm.PluginData{ //插件英文索引
		Name: "复读", //中文插件名
		Help: "- 复读...\n" +
			"- 用markdown渲染",
		DataFolder: "echo",
	})
	en.OnRex(`^复读([\s\S]*)`).SetBlock(true).Require(rosm.Master).Handle(func(ctx *rosm.Ctx) { //正则的触发方式
		segments := ctx.AtSegments(ctx.Arg(1))
		// 复读不触发全体通知。
		for i, seg := range segments {
			if seg.Type == "at" && seg.AtId() == "all" {
				segments[i] = message.Text("@全体成员")
			}
		}
		ctx.Send(segments...)
	})
	en.OnRex("^复纯(.*)").Guard(rosm.NoAtForOther()).Handle(func(ctx *rosm.Ctx) {
		ctx.Send(message.Image("url://" + ctx.Arg(1)))
	})
	en.OnRex(`^解析([\s\S]*)$`).Guard(rosm.NoAtForOther()).Handle(func(ctx *rosm.Ctx) {
		m := ctx.SendCustom(ctx.Arg(1))
		if m["code"] != "0" {
			ctx.Send(message.Text("发送失败: ", m["state"]))
		}
	})
	en.OnRex(`^用markdown渲染([\s\S]+)$`).Suggest("用markdown渲染").Handle(func(ctx *rosm.Ctx) {
		r, err := rosm.CallFunc("echo.draw.md", ctx.AtText(ctx.Arg(1)))
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Image("file://" + r[0].(string)))
	})
}
