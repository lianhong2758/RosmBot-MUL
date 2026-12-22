package rosm

import (
	"bytes"
	"strings"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/message"
	log "github.com/sirupsen/logrus"
)

type logBot struct{ Boter }

func (logBot) Card() *BotCard { return &BotCard{MUL: MUL{BotType: "local"}} }

func (logBot) BotSend(_ *Ctx, m ...message.MessageSegment) H {
	if len(m) == 0 {
		return H{"code": "1"}
	}
	return H{"code": "0"}
}

func (logBot) BotSendCustom(*Ctx, any) H { return H{"code": "0"} }

func TestMessageLogs(t *testing.T) {
	prev := *config
	logger := log.StandardLogger()
	out, level := logger.Out, logger.Level
	defer func() { *config = prev; log.SetOutput(out); log.SetLevel(level) }()
	var buf bytes.Buffer
	log.SetOutput(&buf)
	log.SetLevel(log.InfoLevel)
	config.LogReceive = true
	config.LogSend = true
	config.LogMessageContent = true
	config.LogMaxLength = 20
	ctx := &Ctx{Bot: logBot{}, Event: Event{GroupID: "-123", User: User{ID: "123"}, Text: "private-body"}}
	ctx.Dispatch()
	ctx.RunWord()
	ctx.Send(message.Image("base64://secret"))
	ctx.SendCustom("secret")
	got := buf.String()
	if strings.Count(got, "←") != 1 || strings.Count(got, "→") != 2 || !strings.Contains(got, "[私聊:123]") || !strings.Contains(got, "private-body") || !strings.Contains(got, "[图片]") || strings.Contains(got, "secret") {
		t.Fatal(got)
	}
	buf.Reset()
	config.LogMessageContent = false
	ctx.Dispatch()
	ctx.Send(message.Text("secret"))
	if strings.Count(buf.String(), "正文已隐藏") != 2 || strings.Contains(buf.String(), "private-body") || strings.Contains(buf.String(), "secret") {
		t.Fatal(buf.String())
	}
	buf.Reset()
	config.LogReceive = false
	config.LogSend = false
	ctx.Dispatch()
	ctx.Send(message.Text("secret"))
	if buf.Len() != 0 {
		t.Fatal(buf.String())
	}
	ctx.Send()
	if !strings.Contains(buf.String(), "发送失败") {
		t.Fatal(buf.String())
	}
}
