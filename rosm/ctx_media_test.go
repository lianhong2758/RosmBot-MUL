package rosm

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/message"
)

type mediaTestBot struct {
	Bot
	Binding
	onPrompt func()
}

func (*mediaTestBot) Card() *BotCard { return &BotCard{} }
func (b *mediaTestBot) BotSend(*Ctx, ...message.MessageSegment) H {
	b.onPrompt()
	return H{"code": "0"}
}

func TestFileWaitCleanup(t *testing.T) {
	e := NewEngine()
	b := new(mediaTestBot)
	b.BindEngine(e)
	c := NewCtx(b, Event{User: User{ID: "me"}, GroupID: "room"})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	b.onPrompt = cancel
	if _, err := c.WithContext(ctx).GetNextFile("上传", time.Second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(e.next.byType) != 0 {
		t.Fatal("cancel left registered waiters")
	}
	if _, err := c.GetNextFile("", time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if len(e.next.byType) != 0 {
		t.Fatal("timeout left registered waiters")
	}
	b.onPrompt = e.next.close
	if _, err := c.GetNextFile("上传", time.Second); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}
