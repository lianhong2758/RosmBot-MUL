package rosm

import "github.com/lianhong2758/RosmBot-MUL/tool/rate"

type MatcherKind uint8

const (
	MatcherEvent MatcherKind = iota
	MatcherWord
	MatcherRegexp
)

func (m *Matcher) SetPriority(priority int) *Matcher { m.priority = priority; return m }

type Matcher struct {
	types      string //匹配事件类型
	rules      []Rule
	handler    Handler
	priority   int      //优先级控制,用于插件的匹配顺序,范围0-9,默认5,数字越小优先级越高
	mul        []string //可用平台
	block      bool     //阻断
	words      []string
	kind       MatcherKind
	PluginNode *PluginData //溯源
}

// 平台限制
func (m *Matcher) MUL(name ...string) *Matcher {
	m.mul = append(m.mul, name...)
	return m
}

// 注册Handle
func (m *Matcher) Handle(h Handler) {
	// 平台过滤与业务规则一起执行。
	m.SetRule(m.mulRule())

	m.handler = h
}

// 阻断器
func (m *Matcher) SetBlock(ok bool) *Matcher {
	m.block = ok
	return m
}

func (m *Matcher) SetRule(r ...Rule) *Matcher {
	m.rules = append(m.rules, r...)
	return m
}

func (m *Matcher) mulRule() Rule {
	return func(ctx *Ctx) bool {
		if len(m.mul) == 0 {
			return true
		}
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
