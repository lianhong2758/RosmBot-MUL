package chatgpt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func TestPlugin(t *testing.T) {
	t.Chdir(t.TempDir())
	oldConfig := cfg
	defer func() { cfg = oldConfig; expire(time.Now().Add(2 * ttl)) }()
	if err := rosm.Default.Init(); err != nil {
		t.Fatal(err)
	}
	defer rosm.Default.Close()
	if len(functions) != 7 || functions["Bash"] == nil {
		t.Fatalf("tool registry: %v", functions)
	}
	c := &rosm.Ctx{}
	c.GroupID = "room"
	c.User.ID = "user1"
	manage(c, "添加预设", "老师 第一行\n第二行")
	manage(c, "设置预设", "老师")
	manage(c, "设置模型", "test h")
	c.User.ID = "user2"
	conf, p, err := snapshot(c)
	if err != nil || p != "第一行\n第二行" || conf.Mode != "test" || conf.DefaultEffort != "high" {
		t.Fatal(conf.Mode, p, err)
	}
	c.GroupID = "room2"
	conf, p, err = snapshot(c)
	if err != nil || p != "" || conf.Mode != "gpt-6-luna" || conf.DefaultEffort != "low" {
		t.Fatal("room isolation")
	}
	c.GroupID = "room"
	manage(c, "删除预设", "老师")
	manage(c, "添加预设", "老师 新内容")
	if _, p, _ := snapshot(c); p != "" {
		t.Fatal("deleted binding revived")
	}
	manage(c, "删除本群预设", "")
	var compressed atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			t.Error("auth")
		}
		if r.URL.Path == "/v1/models" {
			fmt.Fprint(w, `{"data":[{"id":"demo"}]}`)
			return
		}
		var req struct {
			Messages []msg
			Tools    []any
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Messages) == 0 {
			t.Error("invalid request")
			return
		}
		last := req.Messages[len(req.Messages)-1]
		if last.Content == "write" || last.Content == "deny" {
			if (last.Content == "write") != (len(req.Tools) > 0) {
				t.Error("tool exposure")
			}
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","tool_calls":[{"type":"function","id":"f","function":{"name":"Write","arguments":"{\"file_path\":\"test.txt\",\"content\":\"ok\"}"}}]}}]}`)
			return
		}
		if last.Role == "tool" && last.ToolID != "f" {
			t.Error("tool id")
		}
		if req.Messages[0].Role == "system" && strings.HasPrefix(req.Messages[0].Content, "压缩") {
			fmt.Fprint(w, `{"choices":[{"message":{"role":"assistant","content":"summary"}}]}`)
			return
		}
		if strings.Contains(req.Messages[0].Content, "summary") {
			compressed.Store(true)
		}
		fmt.Fprintf(w, `{"choices":[{"message":{"role":"assistant","content":"%d"}}]}`, len(req.Messages))
	}))
	defer srv.Close()
	cfg.ProxyURL = srv.URL
	cfg.Apikey = "test"
	manage(c, "获取模型列表", "")
	if !strings.Contains(manage(c, "查看模型列表", ""), "demo") {
		t.Fatal("models")
	}
	if chat(c, "hi") != "1" || chat(c, "again") != "3" {
		t.Fatal("history")
	}
	c.User.ID = "user1"
	if chat(c, "hi") != "1" {
		t.Fatal("user isolation")
	}
	c.GroupID = "room2"
	if chat(c, "hi") != "1" {
		t.Fatal("room isolation")
	}
	chat(c, "reset")
	if chat(c, "hi") != "1" {
		t.Fatal("reset")
	}
	expire(time.Now().Add(ttl))
	if chat(c, "hi") != "1" {
		t.Fatal("expiry")
	}
	ctx := context.Background()
	if _, err := run(ctx, cfg, nil, "deny", false); err == nil {
		t.Fatal("ordinary user executed tool")
	}
	path := "data/chatgpt/workspace/test.txt"
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("unauthorized write")
	}
	if _, err := run(context.WithValue(ctx, approvalKey{}, approval(func(context.Context, string) error { return nil })), cfg, nil, "write", true); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "ok" {
		t.Fatal("write", err)
	}
	s := session{history: []msg{text("user", strings.Repeat("a", 5000)), text("assistant", "ok")}}
	cfg.ContextBytes = 4096
	if _, err := s.turn(ctx, cfg, nil, "hi", false); err != nil || !compressed.Load() {
		t.Fatal("compression", err)
	}
}
