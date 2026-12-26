package onplugin

import (
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func init() {
	// 插件管理绕过全局静默规则，菜单仍需单独检查。
	en.OnWord("help", "帮助").NoAt().Guard(func(ctx *rosm.Ctx) bool {
		return ctx.IsPrivate || ctx.IsAtMe || ctx.Card().BotType == "local"
	}, (*rosm.Ctx).ResponseEnabled).Handle(showMenu)
	en.OnCommand("用法").NoAt().Usage("<插件名或序号>").Handle(showUsage)
}

func menuNames(plugins map[string]*rosm.PluginNode) []string {
	return slices.Sorted(maps.Keys(plugins))
}

func findPlugin(plugins map[string]*rosm.PluginNode, query string) *rosm.PluginNode {
	if p := plugins[query]; p != nil {
		return p
	}
	if i, err := strconv.Atoi(query); err == nil && i > 0 && i <= len(plugins) {
		return plugins[menuNames(plugins)[i-1]]
	}
	return nil
}

func helpPrefix(keyword string) string {
	for _, word := range []string{"help", "帮助", "用法"} {
		if prefix, ok := strings.CutSuffix(keyword, word); ok {
			return prefix
		}
	}
	return ""
}

func showMenu(ctx *rosm.Ctx) { sendHelp(ctx, renderMenu(ctx, rosm.GetPlugins())) }

func showUsage(ctx *rosm.Ctx) {
	name := strings.TrimSpace(ctx.Text[len(ctx.Keyword):])
	if name == "" {
		showMenu(ctx)
		return
	}
	prefix := helpPrefix(ctx.Keyword)
	plugin := findPlugin(rosm.GetPlugins(), name)
	if plugin == nil {
		ctx.Send(message.Text("未找到插件「", name, "」，发送 ", prefix, "help 查看插件名和序号。"))
		return
	}
	sendHelp(ctx, renderUsage(plugin, pluginStatus(ctx, plugin), prefix))
}

func pluginStatus(ctx *rosm.Ctx, plugin *rosm.PluginNode) string {
	if rosm.PluginIsOn(plugin)(ctx) {
		return "已启用"
	}
	return "已停用"
}
