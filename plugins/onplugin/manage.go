package onplugin

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

var en = rosm.Register(rosm.Plugin{
	Name:        "插件管理",
	Description: "浏览插件信息，管理当前会话的插件开关",
})

func init() {
	en.OnRex(`^/启用\s*(.*)`).NoAt().Suggest("/启用").Usage("<插件名>").Handle(func(ctx *rosm.Ctx) {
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
	en.OnRex(`^/禁用\s*(.*)`).NoAt().Suggest("/禁用").Usage("<插件名>").Handle(func(ctx *rosm.Ctx) {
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
	response := rosm.Default.ResponsePlugin()
	response.OnWord("早安").Require(rosm.Administrator).NoAt().Description("恢复当前会话的响应").Handle(func(ctx *rosm.Ctx) {
		if ctx.ResponseEnabled() {
			ctx.Send(message.Text("早安,", rosm.GetRandBotName(), "已经在认真工作了喵~"))
			return
		}
		if err := ctx.SetResponseEnabled(true); err != nil {
			ctx.Send(message.Text("恢复响应失败：", err))
			return
		}
		ctx.Send(message.Text("早安,", rosm.GetRandBotName(), "开始工作了喵~"))
	})
	response.OnWord("晚安").Require(rosm.Administrator).NoAt().Description("让当前会话进入静默").Handle(func(ctx *rosm.Ctx) {
		if !ctx.ResponseEnabled() {
			ctx.Send(message.Text("晚安,Zzz~"))
			return
		}
		if err := ctx.SetResponseEnabled(false); err != nil {
			ctx.Send(message.Text("静默失败：", err))
			return
		}
		ctx.Send(message.Text("晚安,", rosm.GetRandBotName(), "要睡觉了喵~"))
	})
	// 静默时仍允许管理插件、查询用法。
	rosm.DeleteOffRule(en)
}
