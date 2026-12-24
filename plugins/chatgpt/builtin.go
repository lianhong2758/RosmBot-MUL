package chatgpt

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"path/filepath"

	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/internal/builtin/memory"
	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/internal/builtin/sequentialthinking"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func withBuiltins(cfg chatConfig) []MCPServerConfig {
	servers := append([]MCPServerConfig(nil), cfg.MCPServers...)
	add := func(name string) {
		for _, s := range servers {
			if s.Name == name {
				return
			}
		}
		servers = append(servers, MCPServerConfig{Name: name, Transport: "builtin", MasterOnly: true})
	}
	if !cfg.Tools.DisableMemory {
		add("memory")
	}
	if !cfg.Tools.DisableSequentialThinking {
		add("sequentialthinking")
	}
	return servers
}

func ownerScope(c *rosm.Ctx) string {
	key := c.SessionKey()
	data, _ := json.Marshal([3]string{key.Platform, key.BotID, key.UserID})
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

func memoryPath(scope string) string {
	return filepath.Join("data", "chatgpt", "memory", scope+".json")
}
func newBuiltin(cfg MCPServerConfig) (*mcp.Server, error) {
	if cfg.scope == "" {
		return nil, fmt.Errorf("missing MCP owner")
	}
	switch cfg.Name {
	case "memory":
		return memory.New(memoryPath(cfg.scope)), nil
	case "sequentialthinking":
		return sequentialthinking.New(), nil
	default:
		return nil, fmt.Errorf("unknown builtin MCP server %q", cfg.Name)
	}
}
