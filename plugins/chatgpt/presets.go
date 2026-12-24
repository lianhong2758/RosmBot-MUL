package chatgpt

import (
	"errors"
	"os"
	"strings"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type presetStore struct{ root *os.Root }

func (p *presetStore) read(name string) (string, error) {
	if name == "" {
		return "", nil
	}
	data, err := p.root.ReadFile(name + ".txt")
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return string(data), err
}

func (p *presetStore) register(en *rosm.PluginNode) {
	en.OnCommand("添加预设").Require(rosm.Master).NoAt().Usage("<名称> <内容>").Handle(func(ctx *rosm.Ctx) {
		modename := ctx.Arg(1)
		content := presetContent(ctx)
		if strings.TrimSpace(content) == "" {
			ctx.Send(message.Text("请提供预设内容"))
			return
		}
		err := p.root.WriteFile(modename+".txt", []byte(content), 0600)
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text("添加预设`", modename, "`成功"))
	})
	en.OnCommand("删除预设").Require(rosm.Master).NoAt().Usage("<名称>").Handle(func(ctx *rosm.Ctx) {
		if len(ctx.Match) != 2 {
			ctx.Send(message.Text("用法：删除预设 <名称>"))
			return
		}
		modename := ctx.Arg(1)
		err := p.root.Remove(modename + ".txt")
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text("删除预设`", modename, "`成功"))
	})
	en.OnCommand("设置预设").Require(rosm.Master).NoAt().Usage("<名称>").Handle(func(ctx *rosm.Ctx) {
		if len(ctx.Match) != 2 {
			ctx.Send(message.Text("用法：设置预设 <名称>"))
			return
		}
		presetName := ctx.Arg(1)
		if info, err := p.root.Stat(presetName + ".txt"); err == nil && info.Mode().IsRegular() {
			//记录预设名
			if err := updateSettings(ctx, func(s *roomSettings) { s.Preset = presetName }); err != nil {
				ctx.Send(message.Text("保存预设失败: ", err))
				return
			}
			ctx.Send(message.Text("设置预设`", presetName, "`成功"))
		} else {
			ctx.Send(message.Text("设置预设`", presetName, "`失败: 预设不存在"))
		}
	})
	en.OnWord("删除本群预设").Require(rosm.Master).NoAt().Handle(func(ctx *rosm.Ctx) {
		if err := updateSettings(ctx, func(s *roomSettings) { s.Preset = "" }); err != nil {
			ctx.Send(message.Text("保存预设失败: ", err))
			return
		}
		ctx.Send(message.Text("已清除当前房间预设"))
	})
	en.OnCommand("查看预设").Require(rosm.Master).NoAt().Usage("<名称或列表>").Handle(func(ctx *rosm.Ctx) {
		if len(ctx.Match) != 2 {
			ctx.Send(message.Text("用法：查看预设 <名称或列表>"))
			return
		}
		if ctx.Arg(1) == "列表" {
			lists := []string{}
			files, err := os.ReadDir(p.root.Name())
			if err != nil {
				ctx.Send(message.Text("读取预设列表失败：", err))
				return
			}
			for _, file := range files {
				if file.Type().IsRegular() && strings.HasSuffix(file.Name(), ".txt") {
					lists = append(lists, strings.TrimSuffix(file.Name(), ".txt"))
				}
			}
			if len(lists) == 0 {
				ctx.Send(message.Reply(), message.Text("当前没有任何预设"))
				return
			}
			ctx.Send(message.Text("当前所有预设:\n", strings.Join(lists, "\n")))
			return
		}
		prese, err := p.read(ctx.Arg(1))
		if err != nil {
			ctx.Send(message.Text("ERROR: ", err))
			return
		}
		ctx.Send(message.Text("预设`", ctx.Arg(1), "`:\n", prese))
	})
}

// 只移除命令和名称后的分隔空白，保留正文内部的缩进、换行及尾部空格。
func presetContent(ctx *rosm.Ctx) string {
	rest := strings.TrimLeftFunc(ctx.Text[len(ctx.Keyword):], unicode.IsSpace)
	return strings.TrimLeftFunc(strings.TrimPrefix(rest, ctx.Arg(1)), unicode.IsSpace)
}
