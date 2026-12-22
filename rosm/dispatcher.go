// 事件的匹配实现
package rosm

import (
	"runtime/debug"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/tool"
	log "github.com/sirupsen/logrus"
)

type MatchStatus uint8

const (
	MatchMiss MatchStatus = iota
	MatchContinue
	MatchBlock
)

type Dispatcher struct{ registry *Registry }

func (ctx *Ctx) RunWord() { ctx.engineOf().dispatch(ctx, "message", false) }

func (ctx *Ctx) RunEvent(kind EventType) bool { return ctx.engineOf().dispatch(ctx, kind, false) }

func (d *Dispatcher) run(ctx *Ctx, kind EventType) (blocked bool) {
	defer func() {
		if v := recover(); v != nil {
			log.Errorf("[rosm] %s panic: %v\n%s", kind, v, tool.BytesToString(debug.Stack()))
		}
	}()
	r := d.registry
	if kind == "message" && ctx.sendNext(AllMessage) {
		return true
	}
	if ctx.sendNext(kind) {
		return true
	}
	if len(r.matchers) == 0 {
		return false
	}
	ctx.on = PluginIsOn(r.plugins[boten.Name])(ctx)
	if kind != "message" {
		return runList(ctx, r.events[kind], kind) == MatchBlock
	}
	if runList(ctx, r.events[AllMessage], AllMessage) == MatchBlock {
		return true
	}
	status := runList(ctx, r.events[kind], kind)
	if status == MatchBlock {
		return true
	}
	matched := status == MatchContinue
	if m := r.words[ctx.Text]; m != nil {
		switch m.execute(ctx, "word") {
		case MatchBlock:
			return true
		case MatchContinue:
			matched = true
		}
	}
	switch runList(ctx, r.regexps, "regexp") {
	case MatchBlock:
		return true
	case MatchContinue:
		matched = true
	}
	if matched {
		return false
	}
	return ctx.sendNext(SurplusMessage) || runList(ctx, r.events[SurplusMessage], SurplusMessage) == MatchBlock
}

func runList(ctx *Ctx, list []*Matcher, kind string) MatchStatus {
	status := MatchMiss
	for _, m := range list {
		switch m.execute(ctx, kind) {
		case MatchBlock:
			return MatchBlock
		case MatchContinue:
			status = MatchContinue
		}
	}
	return status
}

func (m *Matcher) execute(ctx *Ctx, kind string) MatchStatus {
	ctx.MatchResult = MatchResult{}
	if kind == "word" {
		ctx.Keyword = ctx.Text
		ctx.Match = []string{ctx.Text}
	}
	p := m.PluginNode
	managed := p.registry != nil && !p.bypass
	passed := (!managed || ctx.on) && m.RulePass(ctx) && (!managed || MatcherIsOn(m)(ctx))
	debug := log.IsLevelEnabled(log.DebugLevel)
	if debug {
		log.Debugf("[rule] %s 类型=%s 通过=%t", m.PluginNode.Name, kind, passed)
	}
	if !passed {
		return MatchMiss
	}
	if debug {
		start := time.Now()
		defer func() { log.Debugf("[plugin] %s 类型=%s 耗时=%s", m.PluginNode.Name, kind, time.Since(start)) }()
	}
	m.handler(ctx)
	if m.block {
		return MatchBlock
	}
	return MatchContinue
}
