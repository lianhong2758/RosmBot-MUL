package onplugin

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func sendHelp(ctx *rosm.Ctx, md string) {
	if !ctx.SendMarkdownImage(md) {
		ctx.Send(message.Text(md))
	}
}

func syntax(info rosm.CommandInfo) string {
	return strings.TrimSpace(strings.Join(info.Names, "、") + " " + info.Usage)
}

func renderMenu(ctx *rosm.Ctx, plugins map[string]*rosm.PluginNode) string {
	var md strings.Builder
	fmt.Fprintf(&md, "# RosmBot  ·  插件介绍\n\n> 当前会话　｜　共 %d 个插件\n\n", len(plugins))
	md.WriteString("| 序号 | 插件名称 | 状态 | 功能简介 |\n| --- | --- | :---: | --- |\n")
	for i, name := range slices.Sorted(maps.Keys(plugins)) {
		desc := strings.Join(strings.Fields(plugins[name].Description()), " ")
		if desc == "" {
			desc = "暂无介绍"
		}
		fmt.Fprintf(&md, "| %02d | **%s** | %s | %s |\n", i+1, strings.ReplaceAll(name, "|", "\\|"), pluginStatus(ctx, plugins[name]), strings.ReplaceAll(desc, "|", "\\|"))
	}
	return md.String()
}

func renderUsage(p *rosm.PluginNode, status string) string {
	var md strings.Builder
	fmt.Fprintf(&md, "# %s  ·  使用指南\n\n> 当前会话　｜　%s\n\n", p.Name(), status)
	if desc := p.Description(); desc != "" {
		md.WriteString(desc + "\n\n")
	}

	const general = "使用方法"
	order := []string{general}
	groups := make(map[string][]string)
	add := func(group, entry string) {
		if !slices.Contains(order, group) {
			order = append(order, group)
		}
		groups[group] = append(groups[group], entry)
	}
	for _, info := range p.Commands() {
		group := general
		if info.Permission != "" {
			group = string(info.Permission) + "权限"
		}
		entry := "`" + syntax(info) + "`"
		if info.Description != "" {
			entry += "　" + info.Description
		}
		add(group, entry)
	}
	group := general
	for _, line := range strings.Split(p.Help(), "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "- ")
		if line == "" {
			continue
		}
		if strings.HasSuffix(line, ":") || strings.HasSuffix(line, "：") {
			group = strings.TrimRight(line, ":：")
			continue
		}
		add(group, "`"+line+"`")
	}
	if len(groups) == 0 {
		md.WriteString("暂无使用说明\n")
	}
	for _, name := range order {
		if len(groups[name]) == 0 {
			continue
		}
		fmt.Fprintf(&md, "## %s\n\n- %s\n\n", name, strings.Join(groups[name], "\n- "))
	}
	md.WriteString("---\n\n**全部插件**　/help　　 **切换插件**　/用法 插件名")
	return md.String()
}
