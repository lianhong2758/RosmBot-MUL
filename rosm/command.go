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

func (m *Matcher) Description(s string) *Matcher { m.info.Description = s; return m }
func (m *Matcher) Hidden() *Matcher              { m.info.Hidden = true; return m }
func (m *Matcher) Private() *Matcher             { return m.Guard(func(ctx *Ctx) bool { return ctx.IsPrivate }) }
func (m *Matcher) Group() *Matcher               { return m.Guard((*Ctx).IsGroup) }
func (m *Matcher) AtMe() *Matcher                { return m.Guard(OnlyAtMe()) }
func (m *Matcher) NoAt() *Matcher                { return m.Guard(NoAtForOther()) }
func (m *Matcher) AtCount(n int) *Matcher        { return m.Guard(OnlyAtN(n)) }

// Usage 声明主用法和其他用法，Description 只说明主用法。
func (m *Matcher) Usage(main string, more ...string) *Matcher {
	m.info.Usage = main
	return m.UsageFor("", more...)
}

// UsageFor 按权限分组展示其他用法，不改变实际权限。空值继承 Require。
func (m *Matcher) UsageFor(permission Permission, usages ...string) *Matcher {
	for _, usage := range usages {
		m.additional = append(m.additional, CommandInfo{Usage: usage, Permission: permission})
	}
	return m
}

// Commands 按注册顺序返回帮助快照，补充用法排在末尾。每个关键词只展示首选前缀。
func (p *PluginNode) Commands() []CommandInfo {
	var out, additional []CommandInfo
	for _, m := range p.matchers {
		info := m.info
		if info.Hidden || len(info.Names) == 0 && info.Usage == "" {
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
		out = append(out, info)
		for _, alt := range m.additional {
			if alt.Permission == "" {
				alt.Permission = info.Permission
			}
			alt.Names = slices.Clone(info.Names)
			additional = append(additional, alt)
		}
	}
	return append(out, additional...)
}
