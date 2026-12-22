package qq

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/RomiChan/websocket"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func testBot() *Bot {
	return &Bot{Config: Config{BotCard: &rosm.BotCard{MUL: rosm.MUL{BotType: "qq-test"}}, BotToken: Token{AppId: "app", AppSecret: "secret"}}}
}

func TestGroupEvent(t *testing.T) {
	c := testBot()
	p := WebsocketPayload{T: "GROUP_MESSAGE_CREATE", D: json.RawMessage(`{"id":"m","author":{"member_openid":"u","id":"old"},"group_openid":"g","content":"<@bot> hi<@a><@a>","mentions":[{"member_openid":"bot","is_you":true},{"member_openid":"a"}]}`)}
	e := c.event(&p, "other")
	if e == nil || e.User.ID != "u" || e.GroupID != "g" || !e.IsAtMe || e.Text != "hi[at][at]" || strings.Join(e.AtList, ",") != "a,a" {
		t.Fatal(e)
	}
	p.T = "GROUP_AT_MESSAGE_CREATE"
	e = c.event(&p, "other")
	if !e.IsAtMe || len(e.AtList) != 3 {
		t.Fatal(e)
	}
	p.T = "MESSAGE_CREATE"
	if c.event(&p, "bot") != nil {
		t.Fatal("missing channel")
	}
}

func TestSendConcurrent(t *testing.T) {
	var tokens atomic.Int32
	var seq sync.Map
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			fmt.Fprintf(w, `{"access_token":"t%d","expires_in":"7200"}`, tokens.Add(1))
		case "/v2/groups/g/messages":
			if r.Header.Get("Authorization") == "QQBot t1" {
				w.WriteHeader(401)
				return
			}
			if r.Header.Get("Authorization") != "QQBot t2" {
				t.Error("auth")
			}
			var m H
			if json.NewDecoder(r.Body).Decode(&m) != nil || m["msg_type"] != float64(0) || m["msg_id"] != "m" {
				t.Error(m)
			}
			if _, dup := seq.LoadOrStore(m["msg_seq"], true); dup {
				t.Error("duplicate sequence")
			}
			fmt.Fprint(w, `{"id":"ok"}`)
		default:
			w.WriteHeader(403)
		}
	}))
	defer srv.Close()
	c := testBot()
	c.api.base = srv.URL
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx := rosm.NewCtx(c, rosm.Event{PlatformType: "GROUP_AT_MESSAGE_CREATE", GroupID: "g", MessageID: "m"})
			if r := c.BotSend(ctx, message.Text("hello")); r["id"] != "ok" {
				t.Error(r)
			}
		}()
	}
	wg.Wait()
	if tokens.Load() != 2 {
		t.Fatal(tokens.Load())
	}
	if c.GetOpenAPI("/denied", nil, nil) == nil {
		t.Fatal("expected HTTP error")
	}
}

func TestGatewayResume(t *testing.T) {
	var connects atomic.Int32
	resumed := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/app/getAppAccessToken":
			fmt.Fprint(w, `{"access_token":"t","expires_in":7200}`)
		case "/gateway":
			fmt.Fprintf(w, `{"url":"ws://%s/ws"}`, r.Host)
		case "/ws":
			u := websocket.Upgrader{}
			ws, err := u.Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer ws.Close()
			ws.SetReadDeadline(time.Now().Add(4 * time.Second))
			ws.WriteJSON(H{"op": 10, "d": H{"heartbeat_interval": 100}})
			var p WebsocketPayload
			if ws.ReadJSON(&p) != nil {
				t.Error("missing handshake")
				return
			}
			switch connects.Add(1) {
			case 1:
				if p.Op != 2 {
					t.Error(p.Op)
				}
				ws.WriteJSON(H{"op": 0, "t": "READY", "s": 9, "d": H{"session_id": "s", "user": H{"id": "bot"}}})
				if ws.ReadJSON(&p) != nil || p.Op != 1 || string(p.D) != "9" {
					t.Error("heartbeat")
				}
				ws.WriteJSON(H{"op": 11})
				ws.WriteJSON(H{"op": 7})
			case 2:
				var d H
				json.Unmarshal(p.D, &d)
				if p.Op != 6 || d["seq"] != float64(9) || d["session_id"] != "s" || d["token"] != "QQBot t" {
					t.Error("resume")
				}
				ws.WriteJSON(H{"op": 0, "t": "RESUMED"})
				if ws.ReadJSON(&p) != nil {
					t.Error("missing heartbeat")
				}
				ws.WriteJSON(H{"op": 11})
				close(resumed)
				ws.ReadJSON(&p)
			}
		}
	}))
	defer srv.Close()
	c, err := New(testBot().Config)
	if err != nil {
		t.Fatal(err)
	}
	c.api.base = srv.URL
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	select {
	case <-resumed:
	case <-time.After(6 * time.Second):
		t.Fatal("timeout")
	}
	if !c.Connected() || c.AtMe() != "<@!bot>" {
		t.Fatal("offline")
	}
	c.Close()
	if c.Connected() {
		t.Fatal("still connected")
	}
}

func TestRoutes(t *testing.T) {
	for k, want := range map[string]string{"C2C_MESSAGE_CREATE": "/v2/users/u/messages", "DIRECT_MESSAGE_CREATE": "/dms/d/messages", "MESSAGE_CREATE": "/channels/g/messages", "GROUP_MESSAGE_CREATE": "/v2/groups/g/messages"} {
		ctx := rosm.NewCtx(testBot(), rosm.Event{PlatformType: k, GroupID: "g", GuildID: "d", User: rosm.User{ID: "u"}})
		if path, _ := route(ctx); path != want {
			t.Error(path)
		}
	}
}

func TestReplayBeforeResumed(t *testing.T) {
	c := testBot()
	s := sessionState{ready: EventReady{SessionID: "s", User: &User{ID: "bot"}}, seq: 9}
	p := WebsocketPayload{T: "C2C_MESSAGE_CREATE", S: 10, D: json.RawMessage(`{"id":"replay","author":{"user_openid":"uid"},"content":"hello"}`)}
	e := c.sessionEvent(&s, &p)
	if e == nil || e.MessageID != "replay" || e.Text != "hello" {
		t.Fatal(e)
	}
	c.sessionEvent(&s, &WebsocketPayload{T: "RESUMED"})
	if s.seq != 10 {
		t.Fatal(s.seq)
	}
}
