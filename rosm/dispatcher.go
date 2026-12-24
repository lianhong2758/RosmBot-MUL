// 事件的匹配实现
package rosm

import (
	"runtime/debug"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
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

func (d *Dispatcher) run(ctx *Ctx, kind EventType, incoming bool) (blocked bool) {
	defer func() {
		if v := recover(); v != nil {
			log.Errorf("[rosm] %s panic: %v\n%s", kind, v, debug.Stack())
		}
	}()
	r := d.registry
	ctx.denied = ""
	if kind == "message" && ctx.sendNext(AllMessage) {
		return true
	}
	if ctx.sendNext(kind) {
		return true
	}
	if len(r.matchers) == 0 {
		return false
	}
	ctx.on = PluginIsOn(r.response)(ctx)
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
	if len(r.commands) > 0 {
		if m := r.commands[commandName(ctx.Text)]; m != nil {
			switch m.execute(ctx, "command") {
			case MatchBlock:
				return true
			case MatchContinue:
				matched = true
			}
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
	if ctx.sendNext(SurplusMessage) {
		return true
	}
	if incoming && ctx.Bot != nil && ctx.on && ctx.denied != "" {
		ctx.Send(message.Text("权限不足，该指令需要", string(ctx.denied), "权限。"))
		return true
	}
	status = runList(ctx, r.events[SurplusMessage], SurplusMessage)
	if status != MatchMiss {
		return status == MatchBlock
	}
	if incoming && ctx.Bot != nil && ctx.on {
		if suggestions := r.suggest(ctx); len(suggestions) > 0 {
			ctx.Send(message.Text("你是不是想用：", strings.Join(suggestions, "、"), "？"))
			return true
		}
	}
	return false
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
	if m.kind == MatcherCommand {
		ctx.Keyword = commandName(ctx.Text)
		ctx.Match = append([]string{ctx.Text}, strings.Fields(ctx.Text[len(ctx.Keyword):])...)
	}
	if m.kind == MatcherWord {
		ctx.Keyword = ctx.Text
		ctx.Match = []string{ctx.Text}
	}
	p := m.PluginNode
	managed := p.registry != nil && !p.bypass
	passed := (!managed || ctx.on) && m.conditions(ctx) && (!managed || MatcherIsOn(m)(ctx))
	if passed && !m.info.Permission.allowed(ctx) {
		if m.kind != MatcherEvent && ctx.denied == "" {
			ctx.denied = m.info.Permission
		}
		passed = false
	}
	debug := log.IsLevelEnabled(log.DebugLevel)
	if debug {
		log.Debugf("[rule] %s 类型=%s 通过=%t", m.PluginNode.meta.Name, kind, passed)
	}
	if !passed {
		return MatchMiss
	}
	if debug {
		start := time.Now()
		defer func() { log.Debugf("[plugin] %s 类型=%s 耗时=%s", m.PluginNode.meta.Name, kind, time.Since(start)) }()
	}
	m.handler(ctx)
	if m.block {
		return MatchBlock
	}
	return MatchContinue
}
