package ob11

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/RomiChan/websocket"
	log "github.com/sirupsen/logrus"
)

// WSClient 正向 WebSocket，负责拨号与断线重连。
type WSClient struct {
	Url, AccessToken string
	current          atomic.Pointer[Conn]
}

func NewWebSocketClient(url, token string) *WSClient { return &WSClient{Url: url, AccessToken: token} }

func (w *WSClient) CallApi(req APIRequest) (APIResponse, error) {
	c := w.current.Load()
	if c == nil {
		return APIResponse{}, io.ErrClosedPipe
	}
	return c.CallApi(req)
}

func (w *WSClient) start(s *Service) (func() error, error) {
	network, address := resolveURI(w.Url)
	header := http.Header{}
	header.Set("X-Client-Role", "Universal")
	header.Set("User-Agent", "RosmBot/1.1.0")
	if w.AccessToken != "" {
		header.Set("Authorization", "Bearer "+w.AccessToken)
	}
	dialer := websocket.Dialer{HandshakeTimeout: s.cfg.handshake(), NetDialContext: func(ctx context.Context, _, addr string) (net.Conn, error) {
		if network == "unix" {
			host, _, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			file, err := base64.RawURLEncoding.DecodeString(host)
			if err != nil {
				return nil, err
			}
			addr = string(file)
		}
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		base := time.Duration(s.cfg.ReconnectInterval) * time.Second
		delay := base
		for s.ctx.Err() == nil {
			ws, res, err := dialer.DialContext(s.ctx, address, header)
			if res != nil && res.Body != nil {
				res.Body.Close()
			}
			if err == nil {
				var connected bool
				connected, err = s.serve(ws, nil)
				if connected {
					delay = base
				}
			}
			if s.ctx.Err() != nil {
				return
			}
			log.Warnf("[ob11/WS] 连接中断，%s 后重试: %v", delay, err)
			select {
			case <-s.ctx.Done():
				return
			case <-time.After(delay):
			}
			delay = min(delay*2, 30*time.Second)
		}
	}()
	return nil, nil
}
