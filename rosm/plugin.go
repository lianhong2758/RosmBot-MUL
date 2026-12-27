// 插件的具体结构
package rosm

import (
	"sync"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/tool/ttl"
)

var (
	//用于映射发送的消息id到触发id
	MessagesMapCache = ttl.NewCache[string, []string](time.Minute * 5)
	MessagesMu       = sync.Mutex{}
)

type (
	// Rule filter the event
	Rule = func(ctx *Ctx) bool
	// Handler 事件处理函数
	Handler = func(ctx *Ctx)
	//meta_event,message,notice,request,all,surplus
	EventType = string
)

const (
	AllMessage     = "all"
	SurplusMessage = "surplus"
)

type Plugin struct {
	Description string
	SettingsDB  string // 额外 SQLite 文件，路径相对 DataFolder。留空时 Mydb() 返回 nil
	DefaultOff  bool   //是否默认禁用
	Name        string
	DataFolder  string // 相对 data 的目录名，留空时不创建插件目录
	Config      any
}

type PluginNode struct {
	storage        pluginStorage
	configSnapshot []byte
	meta           Plugin
	matchers       []*Matcher
	registry       *Registry
	start, close   func() error
	bypass         bool
}

func (p *PluginNode) Name() string        { return p.meta.Name }
func (p *PluginNode) Folder() string      { return p.meta.DataFolder }
func (p *PluginNode) Description() string { return p.meta.Description }

// 元事件
func (p *PluginNode) OnMetaEvent() *Matcher {
	return p.On("meta_event")
}

// message
func (p *PluginNode) OnMessage() *Matcher {
	return p.On("message").Block(true)
}

// notice
func (p *PluginNode) OnNotice() *Matcher {
	return p.On("notice")
}

// request
func (p *PluginNode) OnRequest() *Matcher {
	return p.On("request")
}

// on 注册一个基础事件响应器，可自定义类型
func (p *PluginNode) On(types string) *Matcher {
	m := &Matcher{
		types:    types,
		block:    false,
		priority: 5,

		PluginNode: p,
	}
	p.registry.add(m)
	p.matchers = append(p.matchers, m)
	return m
}

// 注册一个消息事件响应器，匹配word消息
func (p *PluginNode) OnWord(words ...string) *Matcher {
	m := p.OnMessage()
	m.kind = MatcherWord
	m.info.Names = append([]string(nil), words...)
	return m
}

// 注册一个消息事件响应器，匹配rex消息
func (p *PluginNode) OnRex(rex string) *Matcher {
	m := p.OnMessage()
	m.rules = append(m.rules, RexRule(rex))
	m.kind = MatcherRegexp
	return m
}

// OnNoticeWithType 只接收指定类型的通知。
func (p *PluginNode) OnNoticeWithType(types ...string) *Matcher {
	m := p.OnNotice().SetRule(NoticeRule(types...))
	return m
}

// 框架独特的事件,匹配所有消息,但不阻断
func (p *PluginNode) OnAllMessage() *Matcher {
	m := p.On("all").Block(false)
	return m
}

// 框架独特的事件,匹配没有插件匹配的消息,类似最低优先级,不阻断
func (p *PluginNode) OnSurplusMessage() *Matcher {
	m := p.On("surplus").Block(false)
	return m
}

func DeleteOffRule(p *PluginNode)             { p.bypass = true }
func (p *PluginNode) OnStart(fn func() error) { p.start = fn }
func (p *PluginNode) OnClose(fn func() error) { p.close = fn }
