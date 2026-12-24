package onplugin

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	// 插件管理绕过全局静默规则，菜单仍需单独检查。
	en.OnWord("help", "帮助").Guard(rosm.NoAtForOther(), func(ctx *rosm.Ctx) bool {
		return ctx.IsPrivate || ctx.IsAtMe || ctx.Card().BotType == "local"
	}, rosm.PluginIsOn(rosm.GetBoten())).Handle(showMenu)
	en.OnRex(`^/用法\s*(.*)`).Guard(rosm.NoAtForOther()).Suggest("/用法").Handle(showUsage)
}

func showMenu(ctx *rosm.Ctx) { sendHelp(ctx, renderMenu(rosm.GetPlugins())) }

func showUsage(ctx *rosm.Ctx) {
	name := strings.TrimSpace(ctx.Arg(1))
	if name == "" {
		showMenu(ctx)
		return
	}
	plugin, ok := rosm.GetPlugins()[name]
	if !ok {
		ctx.Send(message.Text("未找到插件「", name, "」，发送 /help 查看插件名。"))
		return
	}
	status := "已停用"
	if rosm.PluginIsOn(plugin)(ctx) {
		status = "已启用"
	}
	sendHelp(ctx, renderUsage(name, status, plugin.Help))
}
