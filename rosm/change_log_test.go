package rosm

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/message"
	log "github.com/sirupsen/logrus"
)

func TestChangeLog(t *testing.T) {
	t.Chdir(t.TempDir())
	cfg := struct{ Apikey, Other string }{Other: "unchanged"}
	e := NewEngine()
	defer e.Close()
	p := e.Registry.Register(Plugin{Name: "audit", Config: &cfg, DataFolder: "audit", SettingsDB: "extra.db"})
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(e.Init())
	var out bytes.Buffer
	prev, level := log.StandardLogger().Out, log.GetLevel()
	defer log.SetOutput(prev)
	defer log.SetLevel(level)
	log.SetOutput(&out)
	log.SetLevel(log.InfoLevel)
	expect := func(parts ...string) {
		t.Helper()
		got := out.String()
		out.Reset()
		if strings.Contains(got, "secret") || len(parts) == 0 && got != "" {
			t.Fatalf("unexpected log %q", got)
		}
		for _, part := range parts {
			if !strings.Contains(got, part) {
				t.Fatalf("missing %s in %q", part, got)
			}
		}
	}
	check(p.LoadConfig())
	check(p.SaveConfig())
	expect()
	cfg.Apikey = "secret"
	check(p.SaveConfig())
	if strings.Contains(out.String(), "Other") {
		t.Fatal(out.String())
	}
	expect("Apikey")
	if strings.Contains(logBody(message.Message{message.Text("/设置 OpenAI apikey secret")}), "secret") {
		t.Fatal("key exposed")
	}
	c := NewCtx(nil, Event{GroupID: "roomA"})
	c.engine = e
	check(c.SetPluginEnabled("audit", false))
	expect("plugin_switch", "roomA", "enabled=false")
	check(c.SetPluginEnabled("audit", false))
	expect()
	extra, err := p.CreateStore("custom")
	check(err)
	for _, s := range []Store{p.DB(), extra} {
		check(s.Set("key", "secret"))
		expect("写入", "key")
		var value string
		check(s.Get("key", &value))
		check(s.Set("key", "secret"))
		check(s.Delete("missing"))
		expect()
		abort := errors.New("rollback")
		err = s.Transaction(func(tx Store) error {
			check(tx.Room(c).Set("roomKey", "secret"))
			check(tx.Delete("key"))
			expect()
			return abort
		})
		if !errors.Is(err, abort) {
			t.Fatal(err)
		}
		expect()
		type setting struct {
			Model string `json:"model"`
		}
		check(Update(s.Room(c), "settings", func(v *setting) { v.Model = "secret" }))
		expect("settings", "roomA", "model")
		check(s.Delete("key"))
		expect("删除", "key")
	}
}
