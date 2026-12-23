package ob11

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/RomiChan/websocket"
	"github.com/tidwall/gjson"
)

// Conn 每次连接独立创建，重连不复用请求表。
type Conn struct {
	ws         *websocket.Conn
	ctx        context.Context
	cancel     context.CancelFunc
	timeout    time.Duration
	seq        atomic.Uint64
	write      chan struct{}
	pending    pendingCalls
	once       sync.Once
	lastActive atomic.Int64
}

func newConn(parent context.Context, ws *websocket.Conn, timeout time.Duration) *Conn {
	ctx, cancel := context.WithCancel(parent)
	return &Conn{ws: ws, ctx: ctx, cancel: cancel, timeout: timeout, write: make(chan struct{}, 1)}
}

func (c *Conn) Done() <-chan struct{} { return c.ctx.Done() }

func (c *Conn) Close() error {
	var err error
	c.once.Do(func() { c.cancel(); err = c.ws.Close() })
	return err
}

func (c *Conn) CallApi(req APIRequest) (APIResponse, error) { return c.Call(context.Background(), req) }

func (c *Conn) Call(parent context.Context, req APIRequest) (APIResponse, error) {
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	req.Echo = c.seq.Add(1)
	ch := c.pending.register(req.Echo)
	defer c.pending.remove(req.Echo)
	if err := c.send(ctx, req); err != nil {
		return APIResponse{}, err
	}
	select {
	case rsp := <-ch:
		return rsp, nil
	case <-ctx.Done():
		return APIResponse{}, ctx.Err()
	case <-c.Done():
		return APIResponse{}, io.ErrClosedPipe
	}
}

func (c *Conn) send(ctx context.Context, req APIRequest) error {
	select {
	case c.write <- struct{}{}:
		defer func() { <-c.write }()
	case <-ctx.Done():
		return ctx.Err()
	case <-c.Done():
		return io.ErrClosedPipe
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if c.ctx.Err() != nil {
		return io.ErrClosedPipe
	}
	deadline, _ := ctx.Deadline()
	if err := c.ws.SetWriteDeadline(deadline); err != nil {
		return err
	}
	if err := c.ws.WriteJSON(req); err != nil {
		c.Close()
		return err
	}
	return nil
}

// 读循环直接投递响应，不等待插件处理。
func (c *Conn) readLoop(bot *Bot, first []byte) error {
	payload := first
	for {
		if len(payload) == 0 {
			kind, data, err := c.ws.ReadMessage()
			if err != nil {
				return err
			}
			if kind != websocket.TextMessage {
				continue
			}
			payload = data
		}
		c.lastActive.Store(time.Now().UnixNano())
		if !gjson.ValidBytes(payload) {
			payload = nil
			continue
		}
		frame := gjson.ParseBytes(payload)
		if echo := frame.Get("echo"); echo.Exists() && echo.Type != gjson.Null {
			c.pending.resolve(APIResponse{
				Echo: echo.Uint(), Status: frame.Get("status").String(),
				RetCode: frame.Get("retcode").Int(), Data: frame.Get("data"),
				Msg: frame.Get("msg").String(), Wording: frame.Get("wording").String(),
			})
		} else if frame.Get("post_type").String() != "meta_event" && frame.Get("post_type").Exists() {
			if id := frame.Get("self_id").Int(); id != 0 && id != bot.selfID {
				return errors.New("ob11: account changed on live connection")
			}
			bot.dispatch(payload)
		}
		payload = nil
	}
}
