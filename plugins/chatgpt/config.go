package chatgpt

import (
	"sync"
	"time"
)

type toolsConfig struct {
	Enabled                   bool
	DisableMemory             bool
	DisableSequentialThinking bool
	LocalAllow                []string
	MaxRounds                 int
	MaxCalls                  int
	CallTimeoutSeconds        int
	TurnTimeoutSeconds        int
}

// MCPServerConfig 描述一个由部署者配置的 MCP 服务，修改后重启生效。
type MCPServerConfig struct {
	scope        string
	Name         string
	Transport    string
	URL          string
	Headers      map[string]string
	Command      string
	Args         []string
	Env          map[string]string
	Dir          string
	AllowedTools []string
	MasterOnly   bool
}

type chatConfig struct {
	Apikey          string
	ProxyURL        string
	Mode            string
	ReasoningEffort string
	Tools           toolsConfig
	MCPServers      []MCPServerConfig
}

const defaultEffort = "minimal"
const defaultBase = "https://aeroaxiom.space/v1"

var configMu sync.RWMutex
var config = chatConfig{
	ProxyURL:        defaultBase,
	ReasoningEffort: defaultEffort,
	Mode:            "gpt-6-luna",
	Tools: toolsConfig{
		Enabled:    true,
		LocalAllow: []string{},
		MaxRounds:  8, MaxCalls: 32, CallTimeoutSeconds: 30, TurnTimeoutSeconds: 180,
	},
}

func configSnapshot() chatConfig {
	configMu.RLock()
	defer configMu.RUnlock()
	cfg := config
	if cfg.ReasoningEffort == "" {
		cfg.ReasoningEffort = defaultEffort
	}
	if cfg.Tools.MaxRounds <= 0 {
		cfg.Tools.MaxRounds = 8
	}
	if cfg.Tools.MaxCalls <= 0 {
		cfg.Tools.MaxCalls = 32
	}
	if cfg.Tools.CallTimeoutSeconds <= 0 {
		cfg.Tools.CallTimeoutSeconds = 30
	}
	if cfg.Tools.TurnTimeoutSeconds <= 0 {
		cfg.Tools.TurnTimeoutSeconds = 180
	}
	cfg.MCPServers = withBuiltins(cfg)
	return cfg
}

func (cfg chatConfig) callTimeout() time.Duration {
	return time.Duration(cfg.Tools.CallTimeoutSeconds) * time.Second
}
