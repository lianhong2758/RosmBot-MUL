package rosm

import (
	"slices"
	"strings"
	"unicode"
)

// CommandInfo 是指令帮助、纠错与权限检查共用的声明。
type CommandInfo struct {
	Names              []string
	Usage, Description string
	Permission         Permission
	Hidden             bool
}

// OnCommand 匹配独立的指令词。Arg(0) 是完整消息，Arg(1) 起按空白分词。
func (p *PluginNode) OnCommand(names ...string) *Matcher {
	m := p.OnWord(names...)
	m.kind = MatcherCommand
	return m
}

func commandName(text string) string {
	if i := strings.IndexFunc(text, unicode.IsSpace); i >= 0 {
		return text[:i]
	}
	return text
}

// Description 说明最近一条用法。没有声明用法时，说明命令本身。
func (m *Matcher) Description(s string) *Matcher {
	if n := len(m.usages); n > 0 {
		m.usages[n-1].Description = s
	} else {
		m.info.Description = s
	}
	return m
}

func (m *Matcher) Hidden() *Matcher       { m.info.Hidden = true; return m }
func (m *Matcher) Private() *Matcher      { return m.Guard(func(ctx *Ctx) bool { return ctx.IsPrivate }) }
func (m *Matcher) Group() *Matcher        { return m.Guard((*Ctx).IsGroup) }
func (m *Matcher) AtMe() *Matcher         { return m.Guard(OnlyAtMe()) }
func (m *Matcher) NoAt() *Matcher         { return m.Guard(NoAtForOther()) }
func (m *Matcher) AtCount(n int) *Matcher { return m.Guard(OnlyAtN(n)) }

// Usage 追加用法，展示时继承 Require 的权限。
func (m *Matcher) Usage(usages ...string) *Matcher {
	return m.UsageFor("", usages...)
}

// UsageFor 仅指定用法的展示分组，不改变执行权限。空权限继承 Require。
func (m *Matcher) UsageFor(permission Permission, usages ...string) *Matcher {
	for _, usage := range usages {
		m.usages = append(m.usages, CommandInfo{Usage: usage, Permission: permission})
	}
	return m
}

// Commands 按注册顺序返回帮助快照，补充用法排在末尾。每个关键词只展示首选前缀。
func (p *PluginNode) Commands() []CommandInfo {
	var out, additional []CommandInfo
	for _, m := range p.matchers {
		info := m.info
		if info.Hidden || len(info.Names) == 0 && len(m.usages) == 0 {
			continue
		}
		info.Names = slices.Clone(info.Names)
		if m.kind == MatcherWord || m.kind == MatcherCommand {
			if len(p.registry.commandPrefixes) == 0 {
				continue
			}
			for i, name := range info.Names {
				info.Names[i] = p.registry.commandPrefixes[0] + name
			}
		}
		if len(m.usages) == 0 {
			out = append(out, info)
			continue
		}
		for i, usage := range m.usages {
			if usage.Permission == "" {
				usage.Permission = info.Permission
			}
			if i == 0 {
				usage.Names = info.Names
				if usage.Description == "" {
					usage.Description = info.Description
				}
				out = append(out, usage)
			} else {
				usage.Names = slices.Clone(info.Names)
				additional = append(additional, usage)
			}
		}
	}
	return append(out, additional...)
}
