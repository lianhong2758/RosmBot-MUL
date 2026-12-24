package qq

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/RomiChan/websocket"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

type sessionState struct {
	ready EventReady
	seq   uint32
}

// GetGeneralWSSGateway 获取通用 WSS 接入点
//
// https://bot.q.qq.com/wiki/develop/api/openapi/wss/url_get.html
func (c *Bot) GetGeneralWSSGateway() (string, error) {
	resp := struct {
		CodeMessageBase
		U string `json:"url"`
	}{}
	err := c.GetOpenAPI(urlGetway, nil, &resp)
	return resp.U, err
}

// GetShardWSSGateway 获取带分片 WSS 接入点
func (c *Bot) GetShardWSSGateway() (*ShardWSSGateway, error) {
	resp := struct {
		CodeMessageBase
		ShardWSSGateway
	}{}
	err := c.GetOpenAPI(urlGetwayWss, nil, &resp)
	if err != nil {
		return nil, err
	}
	return &resp.ShardWSSGateway, err
}

func (c *Service) connect(ctx context.Context, s *sessionState, disconnectedAt time.Time) error {
	var gw ShardWSSGateway
	path := urlGetway
	if c.ShardIndex != 0 {
		path = urlGetwayWss
	}
	if err := c.call(ctx, "GET", path, nil, &gw); err != nil {
		return err
	}
	if c.ShardIndex == 0 {
		gw.Shards = 1
	}
	if gw.Shards <= int(c.ShardIndex) || gw.Shards > 255 {
		return errors.New("qq: invalid shard")
	}
	dialer := websocket.Dialer{HandshakeTimeout: 10 * time.Second}
	conn, resp, err := dialer.DialContext(ctx, gw.URL, nil)
	if resp != nil {
		resp.Body.Close()
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	conn.SetReadLimit(8 << 20)
	conn.SetReadDeadline(time.Now().Add(15 * time.Second))
	var hello WebsocketPayload
	if err = conn.ReadJSON(&hello); err != nil {
		return err
	}
	ms, err := hello.GetHeartbeatInterval()
	if err != nil || ms == 0 {
		return errors.New("qq: invalid hello")
	}
	interval := time.Duration(ms) * time.Millisecond
	write := func(op OpCode, d any) error {
		conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		return conn.WriteJSON(H{"op": op, "d": d})
	}
	auth, err := c.authorization(ctx, "")
	if err != nil {
		return err
	}
	if s.ready.SessionID != "" {
		err = write(OpCodeResume, H{"token": auth, "session_id": s.ready.SessionID, "seq": s.seq})
	} else {
		err = write(OpCodeIdentify, OpCodeIdentifyMessage{Token: auth, Intents: c.Intents, Shard: [2]byte{byte(c.ShardIndex), byte(gw.Shards)}})
	}
	if err != nil {
		return err
	}
	// 单独读取，所有写入、序列更新及心跳均由当前循环串行处理。
	var readErr error
	packets := make(chan WebsocketPayload)
	quit := make(chan struct{})
	defer close(quit)
	go func() {
		defer close(packets)
		for {
			var p WebsocketPayload
			if readErr = conn.ReadJSON(&p); readErr != nil {
				return
			}
			select {
			case packets <- p:
			case <-quit:
				return
			}
		}
	}()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	pending := false
	online := false
	heartbeat := func() error {
		var seq any
		if s.seq != 0 {
			seq = s.seq
		}
		pending = true
		return write(OpCodeHeartbeat, seq)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if pending {
				return errors.New("qq: 心跳超时")
			}
			if err = heartbeat(); err != nil {
				return err
			}
		case p, ok := <-packets:
			if !ok {
				// packets 关闭后才能读取 readErr。
				var ce *websocket.CloseError
				if errors.As(readErr, &ce) && ce.Code >= 4000 {
					if ce.Code == 4914 || ce.Code == 4915 {
						return errGatewayDisabled
					}
					if ce.Code != 4009 {
						*s = sessionState{}
					}
					return errors.New("qq: gateway close code " + strconv.Itoa(ce.Code))
				}
				return errors.New("qq: gateway closed")
			}
			switch p.Op {
			case OpCodeHeartbeatACK:
				pending = false
			case OpCodeHeartbeat:
				if err = heartbeat(); err != nil {
					return err
				}
			case OpCodeReconnect:
				return errReconnectRequested
			case OpCodeInvalidSession:
				*s = sessionState{}
				return errors.New("qq: 会话失效")
			case OpCodeDispatch:
				if p.T == "READY" {
					r, e := p.GetEventReady()
					if e != nil || r.User == nil || r.User.ID == "" || r.SessionID == "" {
						return errors.New("qq: invalid READY")
					}
					s.ready = r
					s.seq = p.S
				}
				if !online && (p.T == "READY" || p.T == "RESUMED") {
					if s.ready.User == nil {
						return errors.New("qq: missing session")
					}
					online = true
					conn.SetReadDeadline(time.Time{})
					c.register(s.ready)
					user := s.ready.User
					if !disconnectedAt.IsZero() {
						status := "已建立新会话"
						if p.T == "RESUMED" {
							status = "会话恢复成功"
						}
						log.Infof("[qq] %s 事件=%s 账号=%q 对端=%s 重连耗时=%s", status, p.T, user.ID, conn.RemoteAddr(), time.Since(disconnectedAt).Round(time.Millisecond))
					} else {
						log.Infof("[qq] 已连接 事件=%s 账号=%q 昵称=%q AppID=%q 对端=%s 分片=%d/%d 心跳=%s",
							p.T, user.ID, user.Username, c.BotToken.AppId, conn.RemoteAddr(), c.ShardIndex+1, gw.Shards, interval)
					}
				}
				if event := c.sessionEvent(s, &p); event != nil {
					go event.WithContext(ctx).Dispatch()
				}
			}
		}
	}
}

var errReconnectRequested = errors.New("qq: reconnect requested")
var errGatewayDisabled = errors.New("qq: 网关拒绝连接（4914/4915），请检查机器人状态和运行环境")

// 恢复时服务器先补发消息，再发送 RESUMED，期间使用上一连接的 READY。
func (c *Bot) sessionEvent(s *sessionState, p *WebsocketPayload) *rosm.Ctx {
	if s.ready.User == nil {
		return nil
	}
	if p.S != 0 {
		s.seq = p.S
	}
	if p.T == "READY" || p.T == "RESUMED" {
		return nil
	}
	return c.event(p, s.ready.User.ID)
}

// GetEventReady OpCodeDispatch READY
func (wp *WebsocketPayload) GetEventReady() (er EventReady, err error) {
	if wp.Op != OpCodeDispatch {
		err = errors.New("[opencode] unexpected OpCode " + strconv.Itoa(int(wp.Op)) + ", T: " + wp.T)
		return
	}
	if wp.T != "READY" {
		err = errors.New("[opencode] unexpected event type " + wp.T + ", T: " + wp.T)
		return
	}
	err = json.Unmarshal(wp.D, &er)
	return
}
