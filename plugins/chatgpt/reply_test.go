package chatgpt

import (
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type replyBot struct {
	testBot
	sent        []message.Message
	rejectImage bool
}

func (b *replyBot) BotSend(_ *rosm.Ctx, m ...message.MessageSegment) rosm.H {
	b.sent = append(b.sent, m)
	if b.rejectImage && m[len(m)-1].Type == "image" {
		return rosm.H{"code": "1"}
	}
	return rosm.H{"code": "0"}
}

func TestReply(t *testing.T) {
	const md = "**原文**\n第二行"
	if err := rosm.RegisterFunc("echo.draw.mdnf", func(args []string) ([]any, error) {
		if len(args) == 1 && args[0] == md {
			return []any{[]byte("png")}, nil
		}
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		content string
		reject  bool
		want    []string
	}{
		{md, false, []string{"image"}},
		{md, true, []string{"image", "text"}},
		{"无法绘制", false, []string{"text"}},
	} {
		b := &replyBot{rejectImage: tc.reject}
		if !sendReply(&rosm.Ctx{Bot: b}, tc.content) || len(b.sent) != len(tc.want) {
			t.Fatal("unexpected sends", b.sent)
		}
		for i, kind := range tc.want {
			m := b.sent[i]
			if len(m) != 2 || m[0].Type != message.Reply().Type || m[1].Type != kind || (kind == "text" && m[1].Text() != tc.content) {
				t.Fatal("unexpected reply", m)
			}
		}
	}
}
