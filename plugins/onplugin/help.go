package onplugin

import (
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	// 插件管理绕过全局静默规则，菜单仍需单独检查。
	en.OnWord("help", "帮助").NoAt().Guard(func(ctx *rosm.Ctx) bool {
		return ctx.IsPrivate || ctx.IsAtMe || ctx.Card().BotType == "local"
	}, (*rosm.Ctx).ResponseEnabled).Handle(showMenu)
	en.OnRex(`^/用法\s*(.*)`).NoAt().Suggest("/用法").Usage("<插件名>").Handle(showUsage)
}

func showMenu(ctx *rosm.Ctx) { sendHelp(ctx, renderMenu(ctx, rosm.GetPlugins())) }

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
	sendHelp(ctx, renderUsage(plugin, pluginStatus(ctx, plugin)))
}

func pluginStatus(ctx *rosm.Ctx, plugin *rosm.PluginNode) string {
	if rosm.PluginIsOn(plugin)(ctx) {
		return "已启用"
	}
	return "已停用"
}
