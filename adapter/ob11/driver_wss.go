package ob11

import (
	"encoding/base64"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/RomiChan/websocket"
	log "github.com/sirupsen/logrus"
)

// WSServer 反向 WebSocket，每个接入连接独立握手、注册与收发。
type WSServer struct {
	Url, AccessToken string
	lstn             net.Listener
	waitn            int
}
type WSSCaller = Conn

func NewWebSocketServer(waitn int, address, token string) *WSServer {
	return &WSServer{Url: address, AccessToken: token, waitn: waitn}
}

func (w *WSServer) start(s *Service) (func() error, error) {
	network, address := resolveURI(w.Url)
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	addr := u.Host
	if network == "unix" {
		file, err := base64.RawURLEncoding.DecodeString(addr)
		if err != nil {
			return nil, err
		}
		addr = string(file)
	}
	listener, err := net.Listen(network, addr)
	if err != nil {
		return nil, err
	}
	w.lstn = listener
	handshakes := make(chan struct{}, max(1, w.waitn))
	up := websocket.Upgrader{HandshakeTimeout: s.cfg.handshake()}
	server := &http.Server{ReadHeaderTimeout: s.cfg.handshake(), Handler: http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
		if u.Path != "" && u.Path != "/" && r.URL.Path != u.Path {
			http.NotFound(out, r)
			return
		}
		if status := checkAuth(r, w.AccessToken); status != http.StatusOK {
			out.WriteHeader(status)
			return
		}
		s.mu.Lock()
		if s.ctx.Err() != nil {
			s.mu.Unlock()
			out.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		s.wg.Add(1)
		s.mu.Unlock()
		defer s.wg.Done()
		select {
		case handshakes <- struct{}{}:
		default:
			out.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		release := func() { <-handshakes }
		conn, err := up.Upgrade(out, r, nil)
		if err != nil {
			release()
			return
		}
		if _, err = s.serve(conn, release); err != nil && s.ctx.Err() == nil {
			log.Warn("[ob11/WSS] 连接结束: ", err)
		}
	})}
	log.Info("[ob11/WSS] 监听 ", listener.Addr())
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("[ob11/WSS] ", err)
			s.cancel()
		}
	}()
	return server.Close, nil
}

func checkAuth(req *http.Request, token string) int {
	if token == "" { // quick path
		return http.StatusOK
	}

	auth := req.Header.Get("Authorization")
	if auth == "" {
		auth = req.URL.Query().Get("access_token")
	} else {
		_, after, ok := strings.Cut(auth, " ")
		if ok {
			auth = after
		}
	}

	switch auth {
	case token:
		return http.StatusOK
	case "":
		return http.StatusUnauthorized
	default:
		return http.StatusForbidden
	}
}
