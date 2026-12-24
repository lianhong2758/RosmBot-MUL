// 插件的具体结构
package rosm

import (
	"sync"
	"time"

	"github.com/FloatTech/ttl"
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

type PluginData struct {
	SettingsDB   string // 插件数据目录下的独立设置库，留空使用共享库
	DefaultOff   bool   //是否默认禁用
	Help         string
	Name         string
	DataFolder   string //"data/xxx/"+
	Config       any
	Matchers     []*Matcher
	registry     *Registry
	start, close func() error
	bypass       bool
}

// 创建插件对象信息
func NewRegist(name, help, dataFolder string, DefaultOff bool, config any) *PluginData {
	return &PluginData{Name: name, Help: help, DataFolder: dataFolder, Config: config, DefaultOff: DefaultOff}
}

// 元事件
func (p *PluginData) OnMetaEvent() *Matcher {
	return p.On("meta_event")
}

// message
func (p *PluginData) OnMessage() *Matcher {
	return p.On("message").SetBlock(true)
}

// notice
func (p *PluginData) OnNotice() *Matcher {
	return p.On("notice")
}

// request
func (p *PluginData) OnRequest() *Matcher {
	return p.On("request")
}

// on 注册一个基础事件响应器，可自定义类型
func (p *PluginData) On(types string) *Matcher {
	m := &Matcher{
		types:    types,
		block:    false,
		priority: 5,

		PluginNode: p,
	}
	p.registry.add(m)
	p.Matchers = append(p.Matchers, m)
	return m
}

// 注册一个消息事件响应器，匹配word消息
func (p *PluginData) OnWord(words ...string) *Matcher {
	m := p.OnMessage()
	m.kind = MatcherWord
	m.words = append([]string(nil), words...)
	return m
}

// 注册一个消息事件响应器，匹配rex消息
func (p *PluginData) OnRex(rex string) *Matcher {
	m := p.OnMessage()
	m.rules = append(m.rules, RexRule(rex))
	m.kind = MatcherRegexp
	return m
}

// 注册一个消息事件响应器，匹配rex消息
func (p *PluginData) OnNoticeWithType(types ...string) *Matcher {
	m := p.OnNotice().SetRule(NoticeRule(types...))
	return m
}

// 框架独特的事件,匹配所有消息,但不阻断
func (p *PluginData) OnAllMessage() *Matcher {
	m := p.On("all").SetBlock(false)
	return m
}

// 框架独特的事件,匹配没有插件匹配的消息,类似最低优先级,不阻断
func (p *PluginData) OnSurplusMessage() *Matcher {
	m := p.On("surplus").SetBlock(false)
	return m
}

// "data/xxx/"+
func (p *PluginData) GetFolder() string {
	return p.DataFolder
}

func GetBotIsOnInThis() func(*Ctx) bool {
	return func(ctx *Ctx) bool {
		return ctx.on
	}
}

func (p *PluginData) GetConfig() any {
	return p.Config
}

func DeleteOffRule(p *PluginData)             { p.bypass = true }
func (p *PluginData) OnStart(fn func() error) { p.start = fn }
func (p *PluginData) OnClose(fn func() error) { p.close = fn }
