package rosm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

func TestArgsAndState(t *testing.T) {
	ctx := NewCtx(nil, Event{Raw: 42, Text: "go 12"})
	if !RexRule("go ([0-9]+)")(ctx) || ctx.Arg(0) != "go 12" || ctx.ArgInt(1) != 12 || ctx.Arg(-1) != "" || ctx.Arg(2) != "" {
		t.Fatal(ctx.Match)
	}
	ctx.Match = []string{"bad", "-7", "3.25", "true", "99999999999999999999999999999999", "1e999"}
	if ctx.ArgInt(0) != 0 || ctx.ArgInt64(1) != -7 || ctx.ArgFloat64(2) != 3.25 || !ctx.ArgBool(3) || ctx.ArgInt64(4) != 0 || ctx.ArgFloat64(5) != 0 {
		t.Fatal("conversion")
	}
	ctx.Set("x", 9)
	if v, ok := GetState[int](ctx, "x"); !ok || v != 9 {
		t.Fatal(v)
	}
	if _, ok := GetState[string](ctx, "x"); ok {
		t.Fatal("type mismatch")
	}
	if v, ok := RawEvent[int](ctx); !ok || v != 42 {
		t.Fatal(v)
	}
	ctx.Delete("x")
	if _, ok := ctx.Get("x"); ok {
		t.Fatal("delete")
	}
}

type promptBot struct {
	Boter
	card BotCard
	send func() H
}

func (b *promptBot) Card() *BotCard                            { return &b.card }
func (b *promptBot) BotSend(*Ctx, ...message.MessageSegment) H { return b.send() }

func TestConversation(t *testing.T) {
	bot := &promptBot{card: BotCard{MUL: MUL{BotType: "local", BotID: "a"}}}
	ctx := NewCtx(bot, Event{GroupID: "room", GuildID: "guild", User: User{ID: "u"}})
	bot.send = func() H {
		for _, change := range []func(*Ctx){func(c *Ctx) { c.GroupID = "other" }, func(c *Ctx) { c.GuildID = "other" }, func(c *Ctx) { c.User.ID = "other" }, func(c *Ctx) { c.IsPrivate = true }, func(c *Ctx) { c.Bot = &promptBot{card: BotCard{MUL: MUL{BotType: "local", BotID: "b"}}} }, func(c *Ctx) { c.Bot = &promptBot{card: BotCard{MUL: MUL{BotType: "qq", BotID: "a"}}} }} {
			other := NewCtx(bot, ctx.Event)
			other.Text = "是"
			change(other)
			if other.sendNext(AllMessage) {
				t.Fatal("cross-session reply")
			}
		}
		reply := NewCtx(bot, ctx.Event)
		reply.Text = "无关"
		if reply.sendNext(AllMessage) {
			t.Fatal("unrelated reply")
		}
		reply.Text = "确认"
		if !reply.sendNext(AllMessage) {
			t.Fatal("missed immediate reply")
		}
		return H{"code": "0"}
	}
	if ok, err := ctx.Confirm("?", time.Second); !ok || err != nil {
		t.Fatal(ok, err)
	}
	bot.send = func() H { return H{"code": "1"} }
	if _, err := ctx.Ask("?", time.Second); err == nil {
		t.Fatal("failed send")
	}
	if _, err := ctx.WaitNext(time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	parent, cancel := context.WithCancel(context.Background())
	bot.send = func() H { cancel(); return H{"code": "0"} }
	if _, err := ctx.WithContext(parent).Ask("?", time.Second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if ctx.sendNext(AllMessage) {
		t.Fatal("leaked waiter")
	}
}

func TestMatcherIsolation(t *testing.T) {
	ctx := NewCtx(nil, Event{Text: "hello 5"})
	m := Matcher{PluginNode: &PluginData{Name: "test"}, rules: []Rule{RexRule("hello ([0-9]+)")}, handler: func(c *Ctx) {
		if c.ArgInt(1) != 5 {
			t.Fatal(c.Match)
		}
	}}
	m.execute(ctx, "regexp")
	m.rules = nil
	m.handler = func(c *Ctx) {
		if c.Arg(1) != "" {
			t.Fatal("stale captures")
		}
	}
	m.execute(ctx, "all")
}
