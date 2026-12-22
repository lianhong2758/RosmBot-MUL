package ob11

import (
	"encoding/json"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"testing"
)

func TestEventConversion(t *testing.T) {
	b := new(Bot)
	e := Event{PostType: "message", MessageType: "group", GroupID: 52, SelfID: 10, UserID: 44, NativeMessage: json.RawMessage(`"[CQ:reply,id=4][CQ:at,qq=10] 查[CQ:at,qq=7]"`)}
	got, ok := b.convertEvent(&e)
	if !ok || got.Text != "查[at]" || got.User.ID != "44" || !got.IsAtMe || got.ReplyID != "4" || got.Message[1].Data["uid"] != "7" {
		t.Fatal(got)
	}
	encoded := MakeMsgContent(rosm.NewCtx(b, got), got.Message...)
	if encoded[1].Data["qq"] != "7" || got.Message[1].Data["uid"] != "7" {
		t.Fatal("modified input")
	}
	e.PostType = "message_sent"
	if _, ok := b.convertEvent(&e); ok {
		t.Fatal("self echo")
	}
	if b.BotSend(rosm.NewCtx(b, rosm.Event{}), message.Text("test"))["code"] != "1" {
		t.Fatal("empty group")
	}
	if _, err := Call(rosm.NewCtx(nil, rosm.Event{}), "dummy", nil); err == nil {
		t.Fatal("missing bot")
	}
}
