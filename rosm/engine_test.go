package rosm

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func isolated(t *testing.T) *Engine {
	t.Helper()
	t.Chdir(t.TempDir())
	e := NewEngine()
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	return e
}

func TestDispatchStages(t *testing.T) {
	e := isolated(t)
	p := e.Registry.Register(&PluginData{Name: "stage"})
	var got []string
	mark := func(s string) Handler { return func(*Ctx) { got = append(got, s) } }
	p.OnAllMessage().Handle(mark("all"))
	p.OnMessage().SetBlock(false).SetRule(func(c *Ctx) bool { return c.Text == "event" }).Handle(mark("message"))
	p.OnWord("skip").SetRule(func(*Ctx) bool { return false }).Handle(mark("unexpected"))
	p.OnWord("go").SetBlock(false).Handle(mark("word"))
	p.OnWord("stop").Handle(mark("stop"))
	p.OnRex("^(go|skip|stop)$").SetBlock(false).Handle(mark("regex"))
	p.OnRex("^go$").SetPriority(1).SetBlock(false).Handle(mark("first"))
	p.OnSurplusMessage().Handle(mark("fallback"))
	p.OnNotice().Handle(mark("notice"))
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text string
		want []string
	}{{"go", []string{"all", "word", "first", "regex"}}, {"skip", []string{"all", "regex"}}, {"stop", []string{"all", "stop"}}, {"other", []string{"all", "fallback"}}, {"event", []string{"all", "message"}}} {
		got = nil
		e.Dispatch(NewCtx(nil, Event{Text: tc.text}))
		if !slices.Equal(got, tc.want) {
			t.Errorf("%s got %v want %v", tc.text, got, tc.want)
		}
	}
	got = nil
	e.Dispatch(NewCtx(nil, Event{Type: "notice"}))
	if !slices.Equal(got, []string{"notice"}) {
		t.Error(got)
	}
}

type fakeService struct {
	Binding
	start func() error
	close func() error
}

func (a *fakeService) Start() error { return a.start() }
func (a *fakeService) Close() error { return a.close() }

func TestStartupRollback(t *testing.T) {
	e := isolated(t)
	var order []string
	fail := errors.New("failed")
	p := e.Registry.Register(&PluginData{Name: "startup"})
	p.OnStart(func() error { order = append(order, "plugin"); return nil })
	p.OnClose(func() error { order = append(order, "-plugin"); return nil })
	for _, name := range []string{"a", "b"} {
		a := &fakeService{start: func() error {
			order = append(order, name)
			if name == "b" {
				return fail
			}
			return nil
		}, close: func() error { order = append(order, "-"+name); return nil }}
		if err := e.Use(a); err != nil || a.Engine() != e {
			t.Fatal(err)
		}
	}
	if err := e.Start(); !errors.Is(err, fail) {
		t.Fatal(err)
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(order, []string{"plugin", "a", "b", "-b", "-a", "-plugin"}) {
		t.Fatal(order)
	}
}

func TestShutdownDrainsWaiters(t *testing.T) {
	e := isolated(t)
	started := make(chan struct{})
	result := make(chan error, 1)
	p := e.Registry.Register(&PluginData{Name: "waiting"})
	p.OnWord("ask").Handle(func(ctx *Ctx) { close(started); _, err := ctx.WaitNext(time.Minute); result <- err })
	if err := e.Start(); err != nil {
		t.Fatal(err)
	}
	go e.Dispatch(NewCtx(logBot{}, Event{Text: "ask", User: User{ID: "user"}}))
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("handler not started")
	}
	if err := e.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestNextPreservesConnectionContext(t *testing.T) {
	e := isolated(t)
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	parent, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := NewCtx(nil, Event{Text: "reply"}).WithContext(parent)
	listener := &Ctx{engine: e}
	next, stop := listener.GetNext(AllMessage, true)
	defer stop()
	e.Dispatch(ctx)
	reply := <-next
	if reply == nil || reply.Context() != parent || reply.Err() != nil {
		t.Fatal("lost connection lifetime")
	}
	cancel()
	if !errors.Is(reply.Err(), context.Canceled) {
		t.Fatal("disconnect ignored")
	}
}

func TestEngineConfigPath(t *testing.T) {
	e := isolated(t)
	prev := config
	copyConfig := *config
	config = &copyConfig
	t.Cleanup(func() { config = prev })
	e.ConfigPath = filepath.Join(t.TempDir(), "other.json")
	if err := os.WriteFile(e.ConfigPath, []byte(`{"CmdStar":["!"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	e.Registry.Register(&PluginData{Name: "custom"}).OnWord("hi").Handle(func(*Ctx) {})
	if err := e.Init(); err != nil {
		t.Fatal(err)
	}
	if e.Registry.words["!hi"] == nil || e.Registry.words["hi"] != nil {
		t.Fatal("custom prefixes not loaded before indexing")
	}
}
