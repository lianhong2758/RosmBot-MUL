package rosm

import (
	"github.com/lianhong2758/RosmBot-MUL/message"
	"testing"
)

func TestMentionMatching(t *testing.T) {
	raw := message.Message{message.AT("bot"), message.Text(" 禁言 "), message.AT("alice"), message.Text(" 60")}
	body, atMe := StripBotPrefix(raw, "bot", nil)
	ctx := NewCtx(nil, Event{Message: body, IsAtMe: atMe})
	if !rulePass(ctx, OnlyAtMe(), OnlyAtN(1), RexRule("^禁言 \\[at\\] ([0-9]+)$")) || ctx.ArgInt(1) != 60 || ctx.At(0) != "alice" || ctx.At(-1) != "" || ctx.At(1) != "" || NoAtForOther()(ctx) {
		t.Fatalf("%q %v", ctx.Text, ctx.AtList)
	}
	if raw[1].Data["text"] != " 禁言 " {
		t.Fatal("modified original message")
	}
}

func TestAtSegments(t *testing.T) {
	ctx := &Ctx{Event: Event{AtList: []string{"a", "b", "a", "all"}}}
	text := "[at] 和 [at][at][at]"
	msg := ctx.AtSegments(text)
	if len(msg) != 5 || msg[0].AtId() != "a" || msg[2].AtId() != "b" || msg[3].AtId() != "a" || msg[4].AtId() != "all" {
		t.Fatal(msg)
	}
	if got := ctx.AtText(text); got != "@用户1 和 @用户2@用户1@全体成员" {
		t.Fatal(got)
	}
	if got := ctx.AtSegments("[at]"); len(got) != 1 || got[0].Type != "text" {
		t.Fatal(got)
	}
}
