package ob11

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/RomiChan/websocket"
	"github.com/lianhong2758/RosmBot-MUL/adapter"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

func startTest(t *testing.T, cfg Config) *Service {
	t.Helper()
	s, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func waitBot(t *testing.T, s *Service, id int64, previous *Bot) *Bot {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if b, ok := s.Bot(id); ok && b != previous && b.Connected() {
			return b
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("account not registered", id)
	return nil
}

func peer(t *testing.T, s *Service, id int64, old *Bot) (*websocket.Conn, *Bot) {
	t.Helper()
	url := "ws://" + s.driver.(*WSServer).lstn.Addr().String() + "/bot"
	ws, _, err := websocket.DefaultDialer.Dial(url, http.Header{"Authorization": {"Bearer test"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if err = ws.WriteJSON(Params{"self_id": id, "post_type": "meta_event"}); err != nil {
		t.Fatal(err)
	}
	return ws, waitBot(t, s, id, old)
}

func request(t *testing.T, ws *websocket.Conn) APIRequest {
	t.Helper()
	var r APIRequest
	if err := ws.ReadJSON(&r); err != nil {
		t.Fatal(err)
	}
	return r
}

func answer(t *testing.T, ws *websocket.Conn, r APIRequest, id int) {
	t.Helper()
	if err := ws.WriteJSON(Params{"echo": r.Echo, "status": "ok", "retcode": 0, "data": Params{"message_id": id}}); err != nil {
		t.Fatal(err)
	}
}

func reverse(t *testing.T) *Service {
	return startTest(t, Config{Types: WSS, URL: "ws://127.0.0.1:0/bot", Token: "test", APITimeout: 2})
}

func TestWSSMultiAccount(t *testing.T) {
	s := reverse(t)
	a, one := peer(t, s, 101, nil)
	b, two := peer(t, s, 202, nil)
	send := func(bot *Bot, event rosm.Event) <-chan rosm.H {
		ch := make(chan rosm.H, 1)
		go func() { ch <- rosm.NewCtx(bot, event).Send(message.AT("8")) }()
		return ch
	}
	first := send(one, rosm.Event{GroupID: "44"})
	second := send(two, rosm.Event{IsPrivate: true, User: rosm.User{ID: "77"}})
	x, y := request(t, a), request(t, b)
	if x.Action != "send_group_msg" || x.Params["group_id"] != float64(44) || y.Action != "send_private_msg" || y.Params["user_id"] != float64(77) {
		t.Fatal(x, y)
	}
	answer(t, b, y, 22)
	answer(t, a, x, 11)
	if (<-first)["id"] != "11" || (<-second)["id"] != "22" {
		t.Fatal("wrong account")
	}
	_, replacement := peer(t, s, 101, one)
	select {
	case <-one.conn.Done():
	case <-time.After(time.Second):
		t.Fatal("old connection active")
	}
	if adapter.GetBoter("101") != replacement {
		t.Fatal("lost replacement")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if s.Connected() || adapter.GetBoter("101") != nil || adapter.GetBoter("202") != nil {
		t.Fatal("stale registration")
	}
}

func TestPendingLifecycle(t *testing.T) {
	s := reverse(t)
	ws, b := peer(t, s, 303, nil)
	call := func(ctx context.Context, action string) <-chan error {
		ch := make(chan error, 1)
		go func() {
			value, err := CallAs[map[string]int](rosm.NewCtx(b, rosm.Event{}).WithContext(ctx), action, nil)
			if err == nil && value["message_id"] != len(action) {
				err = errors.New("wrong echo")
			}
			ch <- err
		}()
		return ch
	}
	check := func() {
		t.Helper()
		p := &b.conn.pending
		p.mu.Lock()
		defer p.mu.Unlock()
		if len(p.calls) != 0 {
			t.Fatal("leaked pending request")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	timeout := call(ctx, "expire")
	late := request(t, ws)
	if !errors.Is(<-timeout, context.DeadlineExceeded) {
		t.Fatal("missing deadline")
	}
	check()
	answer(t, ws, late, 0)
	a := call(context.Background(), "a")
	ra := request(t, ws)
	bb := call(context.Background(), "bb")
	rb := request(t, ws)
	answer(t, ws, rb, 2)
	answer(t, ws, rb, 99)
	answer(t, ws, ra, 1)
	if err := <-a; err != nil {
		t.Fatal(err)
	}
	if err := <-bb; err != nil {
		t.Fatal(err)
	}
	check()
	pending := call(context.Background(), "disconnect")
	request(t, ws)
	ws.Close()
	select {
	case err := <-pending:
		if err == nil {
			t.Fatal("disconnected call succeeded")
		}
	case <-time.After(time.Second):
		t.Fatal("disconnect did not wake caller")
	}
	check()
	if _, err := b.conn.CallApi(APIRequest{}); err == nil {
		t.Fatal("write after close")
	}
	check()
}

func TestWSReconnect(t *testing.T) {
	peers := make(chan *websocket.Conn, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" {
			w.WriteHeader(403)
			return
		}
		up := websocket.Upgrader{}
		ws, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		if err := ws.WriteJSON(Params{"self_id": 404, "post_type": "meta_event"}); err != nil {
			ws.Close()
			return
		}
		peers <- ws
	}))
	defer server.Close()
	s := startTest(t, Config{Types: WS, Token: "test", URL: "ws" + strings.TrimPrefix(server.URL, "http"), ReconnectInterval: 1})
	one := waitBot(t, s, 404, nil)
	(<-peers).Close()
	two := waitBot(t, s, 404, one)
	defer (<-peers).Close()
	if one.Connected() || !two.Connected() {
		t.Fatal("stale socket")
	}
	s.Close()
}

func TestReverseAuth(t *testing.T) {
	s := reverse(t)
	endpoint := "ws://" + s.driver.(*WSServer).lstn.Addr().String() + "/bot"
	for token, want := range map[string]int{"": 401, "wrong": 403} {
		ws, res, err := websocket.DefaultDialer.Dial(endpoint+"?access_token="+token, nil)
		if err == nil {
			ws.Close()
			t.Fatal("unauthorized")
		}
		if res == nil || res.StatusCode != want {
			t.Fatal(err)
		}
		res.Body.Close()
	}
}

// 首帧为群消息时，必须经过正常分发且能在同一连接上回复。
func TestFirstMessageReply(t *testing.T) {
	s := reverse(t)
	next, stop := new(rosm.Ctx).GetNext(rosm.AllMessage, true, rosm.OnlyTheUser("17"))
	defer stop()
	url := "ws://" + s.driver.(*WSServer).lstn.Addr().String() + "/bot?access_token=test"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	ws.SetReadDeadline(time.Now().Add(4 * time.Second))
	if err = ws.WriteJSON(Params{"self_id": 1234, "post_type": "message", "message_type": "group", "group_id": 10, "user_id": 17, "message_id": 12, "message": "[CQ:at,qq=1234] 你好"}); err != nil {
		t.Fatal(err)
	}
	select {
	case ctx := <-next:
		if !ctx.IsAtMe || ctx.Text != "你好" || ctx.Card().BotID != "1234" {
			t.Fatal(ctx.Event)
		}
		done := make(chan rosm.H, 1)
		go func() { done <- ctx.Send(message.Reply(), message.Text("收到")) }()
		req := request(t, ws)
		if req.Action != "send_group_msg" || req.Params["group_id"] != float64(10) {
			t.Fatal(req)
		}
		answer(t, ws, req, 321)
		if result := <-done; result["id"] != "321" {
			t.Fatal(result)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("dropped first frame")
	}
}

func TestCloseDuringHandshake(t *testing.T) {
	s := reverse(t)
	url := "ws://" + s.driver.(*WSServer).lstn.Addr().String() + "/bot?access_token=test"
	ws, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	done := make(chan error, 1)
	go func() { done <- s.Close() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("handshake blocked shutdown")
	}
}

func TestConfigValidation(t *testing.T) {
	for _, cfg := range []Config{{Types: "invalid", URL: "ws://localhost"}, {Types: WS, URL: ""}, {Types: WSS, URL: "127.0.0.1:0", APITimeout: -1}} {
		if _, err := New(cfg); err == nil {
			t.Fatal(cfg)
		}
	}
}

func TestAPIErrorAndCancel(t *testing.T) {
	s := reverse(t)
	ws, b := peer(t, s, 505, nil)
	ctx := rosm.NewCtx(b, rosm.Event{})
	parent, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Call(ctx.WithContext(parent), "cancelled", nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { _, err := Call(ctx, "bad_action", nil); done <- err }()
	req := request(t, ws)
	if req.Action != "bad_action" {
		t.Fatal(req)
	}
	if err := ws.WriteJSON(Params{"echo": req.Echo, "status": "failed", "retcode": 1404}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "1404") {
		t.Fatal(err)
	}
}
