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
	result, err := rosm.CallFunc("echo.draw.md", md)
	if err == nil && len(result) > 0 {
		if path, ok := result[0].(string); ok && path != "" {
			if ctx.Send(message.Image("file://" + path))["code"] == "0" {
				return
			}
		}
	}
	ctx.Send(message.Text(md))
}

func commands(help string) []string {
	var lines []string
	for _, line := range strings.Split(help, "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- "))
		if line != "" {
			lines = append(lines, line)
		}
	}
	if len(lines) == 0 {
		return []string{"暂无使用说明"}
	}
	return lines
}

func renderMenu(plugins map[string]*rosm.PluginData) string {
	var md strings.Builder
	fmt.Fprintf(&md, "# RosmBot  ·  插件菜单\n\n> 共 %d 个插件　｜　查看详情请发送 ` /用法 插件名 `\n\n", len(plugins))
	md.WriteString("| 序号 | 插件名称 | 指令示例 |\n| --- | --- | --- |\n")
	for i, name := range slices.Sorted(maps.Keys(plugins)) {
		example, _, _ := strings.Cut(commands(plugins[name].Help)[0], " | ")
		fmt.Fprintf(&md, "| %02d | **%s** | `%s` |\n", i+1, name, example)
	}
	md.WriteString("\n**试一试**　/用法 插件管理")
	return md.String()
}

func renderUsage(name, status, help string) string {
	var md strings.Builder
	fmt.Fprintf(&md, "# %s  ·  使用指南\n\n> 当前会话　｜　%s\n\n## 使用方法\n\n", name, status)
	for _, line := range commands(help) {
		if strings.HasSuffix(line, ":") || strings.HasSuffix(line, "：") {
			fmt.Fprintf(&md, "## %s\n\n", strings.TrimRight(line, ":："))
			continue
		}
		fmt.Fprintf(&md, "- `%s`\n", line)
	}
	md.WriteString("\n---\n\n**全部插件**　/help　　 **切换插件**　/用法 插件名")
	return md.String()
}
