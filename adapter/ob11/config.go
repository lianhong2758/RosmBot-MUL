package ob11

import (
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

const BotType = "OneBot V11"
const (
	WS  = "WS"
	WSS = "WSS"
)

// Config 中超时和重连间隔以秒计。
type Config struct {
	URL               string   `json:"url"`
	Token             string   `json:"access_token"`
	Types             string   `json:"types"`
	Master            []string `json:"master_id"`
	APITimeout        int      `json:"api_timeout"`
	ReconnectInterval int      `json:"reconnect_interval"`
	HandshakeTimeout  int      `json:"handshake_timeout"`
}

func DefaultConfig() Config {
	return Config{Types: WS, URL: "ws://127.0.0.1:6700", APITimeout: 15, ReconnectInterval: 3, HandshakeTimeout: 10}
}

func NewConfig(path string) (*Service, error) {
	cfg := DefaultConfig()
	if err := rosm.LoadBotConfig(path, &cfg); err != nil {
		return nil, err
	}
	return New(cfg)
}

func (c *Config) validate() error {
	c.Types = strings.ToUpper(strings.TrimSpace(c.Types))
	if c.Types != WS && c.Types != WSS {
		return fmt.Errorf("ob11: unknown types %q, expected WS or WSS", c.Types)
	}
	d := DefaultConfig()
	if c.APITimeout == 0 {
		c.APITimeout = d.APITimeout
	}
	if c.HandshakeTimeout == 0 {
		c.HandshakeTimeout = d.HandshakeTimeout
	}
	if c.ReconnectInterval == 0 {
		c.ReconnectInterval = d.ReconnectInterval
	}
	if c.APITimeout < 1 || c.APITimeout > 86400 || c.HandshakeTimeout < 1 || c.HandshakeTimeout > 86400 || c.ReconnectInterval < 1 || c.ReconnectInterval > 30 {
		return fmt.Errorf("ob11: invalid timeout or reconnect interval")
	}
	if c.Types == WSS && !strings.Contains(c.URL, "://") {
		c.URL = "ws://" + c.URL
	}
	network, address := resolveURI(c.URL)
	u, err := url.Parse(address)
	if err != nil || u.Host == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		return fmt.Errorf("ob11: invalid WebSocket address")
	}
	if c.Types == WSS && network != "unix" && u.Port() == "" {
		return fmt.Errorf("ob11: WSS requires a listening port")
	}
	if c.Types == WSS && u.Scheme == "wss" {
		return fmt.Errorf("ob11: WSS listener requires ws:// behind a TLS proxy")
	}
	switch network {
	case "tcp", "tcp4", "tcp6", "unix":
	default:
		return fmt.Errorf("ob11: unsupported network %q", network)
	}
	return nil
}

func (c Config) handshake() time.Duration { return time.Duration(c.HandshakeTimeout) * time.Second }
