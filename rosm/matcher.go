package rosm

import "github.com/lianhong2758/RosmBot-MUL/tool/rate"

type MatcherKind uint8

const (
	MatcherEvent MatcherKind = iota
	MatcherWord
	MatcherRegexp
	MatcherCommand
)

func (m *Matcher) Priority(priority int) *Matcher { m.priority = priority; return m }

// Permission 表示能够向用户说明的指令权限。
type Permission string

const (
	Master        Permission = "机器人主人"
	Administrator Permission = "群管理员及以上"
	Owner         Permission = "群主及以上"
)

func (p Permission) allowed(ctx *Ctx) bool {
	switch p {
	case "":
		return true
	case Master:
		return ctx.IsMaster()
	case Administrator:
		return ctx.IsAdmin()
	case Owner:
		return ctx.IsOwner()
	default:
		return false
	}
}

func (m *Matcher) Require(p Permission) *Matcher { m.info.Permission = p; return m }

// Guard 只接受无副作用的访问条件，用于实际匹配与纠错候选过滤。
func (m *Matcher) Guard(r ...Rule) *Matcher { m.guards = append(m.guards, r...); return m }

// Suggest 为正则指令声明可显示的指令名，不包含参数。
func (m *Matcher) Suggest(names ...string) *Matcher {
	if m.kind != MatcherRegexp {
		panic("rosm: Suggest requires OnRex")
	}
	m.info.Names = append(m.info.Names, names...)
	return m
}

type Matcher struct {
	info       CommandInfo
	additional []CommandInfo
	guards     []Rule

	customRules bool
	types       string //匹配事件类型
	rules       []Rule
	handler     Handler
	priority    int      //优先级控制,用于插件的匹配顺序,范围0-9,默认5,数字越小优先级越高
	mul         []string //可用平台
	block       bool     //阻断

	kind       MatcherKind
	PluginNode *PluginNode //溯源
}

// 平台限制
func (m *Matcher) MUL(name ...string) *Matcher {
	m.mul = append(m.mul, name...)
	return m
}

// 注册Handle
func (m *Matcher) Handle(h Handler) {
	// 平台过滤与业务规则一起执行。
	if len(m.mul) > 0 {
		m.Guard(m.mulRule())
	}

	m.handler = h
}

// 阻断器
func (m *Matcher) Block(ok bool) *Matcher {
	m.block = ok
	return m
}

func (m *Matcher) SetRule(r ...Rule) *Matcher {
	m.customRules = true
	m.rules = append(m.rules, r...)
	return m
}

func (m *Matcher) mulRule() Rule {
	return func(ctx *Ctx) bool {
		for _, value := range m.mul {
			if value == ctx.Card().BotType {
				return true
			}
		}
		return false
	}
}

// Limit 限速器
// postfn 当请求被拒绝时的操作
func (m *Matcher) Limit(limiterfn func(*Ctx) *rate.Limiter, postfn ...func(*Ctx)) *Matcher {
	m.SetRule(func(ctx *Ctx) bool {
		if limiterfn(ctx).Acquire() {
			return true
		}
		if len(postfn) > 0 {
			for _, fn := range postfn {
				fn(ctx)
			}
		}
		return false
	})
	return m
}
