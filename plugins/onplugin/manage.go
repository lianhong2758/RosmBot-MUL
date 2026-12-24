package onplugin

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

var en = rosm.Register(&rosm.PluginData{
	Name: "插件管理",
	Help: "- /help\n- /帮助\n- /用法 插件名\n" +
		"- /禁用 插件名\n" +
		"- /启用 插件名",
})

func init() {
	en.OnRex(`^/启用\s*(.*)`).Guard(rosm.NoAtForOther()).Suggest("/启用").Handle(func(ctx *rosm.Ctx) {
		name := strings.TrimSpace(ctx.Arg(1))
		if _, ok := rosm.GetPlugins()[name]; !ok {
			ctx.Send(message.Text("未找到插件: ", name))
			return
		}
		err := rosm.PluginDB.InsertOff(name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID), false)
		if err != nil {
			ctx.Send(message.Text(name, "启用失败,ERROR: ", err))
			return
		}
		ctx.Send(message.Text(name, "已启用..."))
	})
	en.OnRex(`^/禁用\s*(.*)`).Guard(rosm.NoAtForOther()).Suggest("/禁用").Handle(func(ctx *rosm.Ctx) {
		name := strings.TrimSpace(ctx.Arg(1))
		if _, ok := rosm.GetPlugins()[name]; !ok {
			ctx.Send(message.Text("未找到插件: ", name))
			return
		}
		err := rosm.PluginDB.InsertOff(name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID), true)
		if err != nil {
			ctx.Send(message.Text(name, "禁用失败,ERROR: ", err))
			return
		}
		ctx.Send(message.Text(name, "已禁用..."))
	})
	en.OnWord(`早安`).Require(rosm.Administrator).Guard(rosm.NoAtForOther()).Handle(func(ctx *rosm.Ctx) {
		on := rosm.PluginIsOn(rosm.GetBoten())(ctx)
		if !on {
			err := rosm.PluginDB.InsertOff(rosm.GetBoten().Name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID), false)
			if err != nil {
				ctx.Send(message.Text("响应失败,ERROR: ", err))
				return
			}
			ctx.Send(message.Text("早安,", rosm.GetRandBotName(), "开始工作了喵~"))
		} else {
			// 已经响应了
			ctx.Send(message.Text("早安,", rosm.GetRandBotName(), "已经在认真工作了喵~"))
		}
	})
	en.OnWord(`晚安`).Require(rosm.Administrator).Guard(rosm.NoAtForOther()).Handle(func(ctx *rosm.Ctx) {
		on := rosm.PluginIsOn(rosm.GetBoten())(ctx)
		if on {
			err := rosm.PluginDB.InsertOff(rosm.GetBoten().Name, tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID), true)
			if err != nil {
				ctx.Send(message.Text("沉默失败,ERROR: ", err))
				return
			}
			ctx.Send(message.Text("晚安,", rosm.GetRandBotName(), "要睡觉了喵~"))
		} else {
			// 已经响应了
			ctx.Send(message.Text("晚安,Zzz~"))
		}
	})
	// 静默时仍允许管理插件、查询用法和唤醒机器人。
	rosm.DeleteOffRule(en)
}
