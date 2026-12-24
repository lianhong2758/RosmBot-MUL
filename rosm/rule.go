// Rule的实现,可以在这里增加更多Rule,也可以在server包增加独属于自己平台的rule
package rosm

import (
	"regexp"
	"strings"
)

// 判断rule
func (m *Matcher) RulePass(ctx *Ctx) bool {
	return m.conditions(ctx) && m.info.Permission.allowed(ctx)
}

func (m *Matcher) conditions(ctx *Ctx) bool {
	return rulePass(ctx, m.rules...) && rulePass(ctx, m.guards...)
}

func rulePass(ctx *Ctx, rs ...Rule) bool {
	for _, v := range rs {
		if !v(ctx) {
			return false
		}
	}
	return true
}

func OnlyAtMe() Rule {
	return func(ctx *Ctx) bool {
		return ctx.IsAtMe
	}
}

// NoAtForOther 排除带有正文 At 的消息，唤醒前缀不占目标位置。
func NoAtForOther() Rule { return func(ctx *Ctx) bool { return !ctx.HasAt() } }

func OnlyAt() Rule { return (*Ctx).HasAt }

func OnlyAtN(n int) Rule { return func(ctx *Ctx) bool { return ctx.AtCount() == n } }

func OnlyTheRoom(roomid, roomid2 string) Rule {
	return func(ctx *Ctx) bool {
		return roomid == ctx.GroupID && roomid2 == ctx.GuildID
	}
}

func OnlyMaster() Rule { return (*Ctx).IsMaster }

// 用于getnext
func OnlyTheUser(id string) Rule {
	return func(ctx *Ctx) bool {
		return id == ctx.User.ID
	}
}

func OnlyReply() Rule { return (*Ctx).IsReply }

// 大于等于群主等权限
func OnlyOverHost() Rule { return (*Ctx).IsOwner }

// 大于等于管理员等权限
func OnlyOverAdministrator() Rule { return (*Ctx).IsAdmin }
func KeyWords(s ...string) Rule {
	return func(ctx *Ctx) bool {
		for _, str := range s {
			if strings.Contains(ctx.Text, str) {
				ctx.Keyword = str
				return true
			}
		}
		return false
	}
}

// 完全匹配词
func WordRule(words ...string) Rule {
	return func(ctx *Ctx) bool {
		for _, v := range words {
			if v == ctx.Text {
				ctx.Keyword = v
				ctx.Match = []string{v}
				return true
			}
		}
		return false
	}
}

// Rex匹配
func RexRule(rex string) Rule {
	r := regexp.MustCompile(rex)
	return func(ctx *Ctx) bool {
		if match := r.FindStringSubmatch(ctx.Text); len(match) > 0 {
			ctx.Match = match
			return true
		}
		return false
	}
}

// Notice事件匹配
func NoticeRule(types ...string) Rule {
	return func(ctx *Ctx) bool {
		for _, v := range types {
			if ctx.NoticeType == v {
				return true
			}
		}
		return false
	}
}
