// 事件的匹配实现
package rosm

import (
	"runtime/debug"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/tool"
	log "github.com/sirupsen/logrus"
)

// 匹配事件
func (ctx *Ctx) RunEvent(types EventType) (block bool) {
	defer func() {
		if pa := recover(); pa != nil {
			log.Errorf("[rosm] RunEvent Err: %v\n%v", pa, tool.BytesToString(debug.Stack()))
		}
	}()
	//bot启用状态
	ctx.on = PluginIsOn(boten)(ctx)
	//next,拥有最高匹配优先级
	if ctx.sendNext(types) {
		return true
	}
	//event
	for _, m := range EventMatch[types] {
		if m.execute(ctx, types) {
			return true
		}
	}
	return false
}

// 匹配修剪好的触发词
func (ctx *Ctx) RunWord() {
	defer func() {
		if pa := recover(); pa != nil {
			log.Errorf("[rosm] RunEvent Err: %v\n%v", pa, tool.BytesToString(debug.Stack()))
		}
	}()
	//全匹配
	if ctx.RunEvent("all") {
		return
	}
	//关键词触发,不检查block
	if m, ok := WordMatch[ctx.Text]; ok {
		m.execute(ctx, "word")
		return
	}
	for _, m := range RegexpMatch {
		if m.execute(ctx, "regexp") {
			return
		}
	}
	//未匹配时触发
	ctx.RunEvent("surplus")
}

func (m *Matcher) execute(ctx *Ctx, kind string) bool {
	ctx.MatchResult = MatchResult{}
	if kind == "word" {
		ctx.Keyword = ctx.Text
		ctx.Match = []string{ctx.Text}
	}
	passed := m.RulePass(ctx)
	debug := log.IsLevelEnabled(log.DebugLevel)
	if debug {
		log.Debugf("[rule] %s 类型=%s 通过=%t", m.PluginNode.Name, kind, passed)
	}
	if !passed {
		return false
	}
	if debug {
		start := time.Now()
		defer func() { log.Debugf("[plugin] %s 类型=%s 耗时=%s", m.PluginNode.Name, kind, time.Since(start)) }()
	}
	m.handler(ctx)
	return m.block
}
