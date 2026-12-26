package chatgpt

import (
	"context"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

type testBot struct {
	rosm.Bot
	sent chan string
}

func (b testBot) Card() *rosm.BotCard       { return &rosm.BotCard{} }
func (b testBot) OnlyMaster(*rosm.Ctx) bool { return true }
func (b testBot) BotSend(_ *rosm.Ctx, m ...message.MessageSegment) rosm.H {
	if len(m) != 2 || m[0].Type != message.Reply().Type {
		return rosm.H{"code": "1"}
	}
	b.sent <- m[1].Text()
	return rosm.H{"code": "0"}
}

func TestControl(t *testing.T) {
	bot := testBot{sent: make(chan string, 1)}
	c := &rosm.Ctx{Bot: bot}
	c.User.ID = "a"
	other := &rosm.Ctx{Bot: bot}
	other.User.ID = "b"
	ctx, end, _ := startTask(c)
	defer end()
	for _, cmd := range []string{"确认", "拒绝", "stop"} {
		done := make(chan error, 1)
		go func() { done <- authorize(ctx, "Bash", `{"command":"echo ok"}`) }()
		var prompt string
		select {
		case prompt = <-bot.sent:
		case <-time.After(time.Second):
			t.Fatal("no confirmation")
		}
		parts := strings.Fields(prompt)
		token := parts[len(parts)-1]
		if chat(other, "确认 "+token) == "" || chat(c, "确认 wrong") == "" {
			t.Fatal("wrong approval accepted")
		}
		if cmd == "stop" {
			chat(c, "stop")
		} else {
			chat(c, cmd+" "+token)
		}
		select {
		case err := <-done:
			if (err == nil) != (cmd == "确认") {
				t.Fatal(cmd, err)
			}
		case <-time.After(time.Second):
			t.Fatal("blocked")
		}
		if chat(c, "确认 "+token) == "" {
			t.Fatal("token reused")
		}
	}
}
func TestBashStop(t *testing.T) {
	if _, err := exec.LookPath(bashPath()); err != nil {
		t.Skip("bash unavailable")
	}
	t.Chdir(t.TempDir())
	old := workspace
	workspace = "."
	defer func() { workspace = old }()
	c := &rosm.Ctx{}
	ctx, end, _ := startTask(c)
	defer end()
	done := make(chan string, 1)
	go func() {
		done <- bash(ctx, `{"command":"echo ready > started; (sleep 1; echo bad > late); echo bad > finished"}`)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat("started"); err == nil {
			break
		}
		select {
		case s := <-done:
			t.Fatal(s)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("bash start timeout")
		}
	}
	chat(c, "stop")
	select {
	case s := <-done:
		if !strings.Contains(s, "取消") {
			t.Fatal(s)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("stop blocked")
	}
	time.Sleep(1200 * time.Millisecond)
	for _, p := range []string{"late", "finished"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("process survived", p)
		}
	}
}

func TestStopRequest(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(3 * time.Second):
		}
	}))
	defer srv.Close()
	c := &rosm.Ctx{}
	ctx, end, _ := startTask(c)
	defer end()
	done := make(chan error, 1)
	go func() { done <- request(ctx, config{Apikey: "test", ProxyURL: srv.URL}, "/models", nil, &struct{}{}) }()
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("start timeout")
	}
	chat(c, "stop")
	select {
	case err := <-done:
		if err == nil || ctx.Err() == nil {
			t.Fatal("request not canceled")
		}
	case <-time.After(time.Second):
		t.Fatal("stop blocked")
	}
}

func TestSessionApproval(t *testing.T) {
	bot := testBot{sent: make(chan string, 1)}
	c := &rosm.Ctx{Bot: bot}
	c.User.ID = "session-owner"
	check := func(first bool) {
		t.Helper()
		ctx, end, ok := startTask(c)
		if !ok {
			t.Fatal("busy")
		}
		defer end()
		s, release := acquire(c.SessionKey())
		defer release()
		ctx = context.WithValue(ctx, sessionContextKey{}, s)
		done := make(chan error, 1)
		go func() { done <- authorize(ctx, "Bash", `{"command":"echo test"}`) }()
		if first {
			select {
			case prompt := <-bot.sent:
				fields := strings.Fields(prompt)
				chat(c, "确认 "+fields[len(fields)-1])
			case <-time.After(time.Second):
				t.Fatal("missing first confirmation")
			}
		}
		select {
		case err := <-done:
			if err != nil || !s.approved {
				t.Fatal("not approved", err)
			}
		case <-time.After(time.Second):
			t.Fatal("unexpected confirmation")
		}
		if err := authorize(ctx, "Write", `{"file_path":"example"}`); err != nil {
			t.Fatal(err)
		}
	}
	check(true)
	check(false)
	chat(c, "reset")
	check(true)
	expire(time.Now().Add(ttl))
	check(true)
	chat(c, "reset")
}
