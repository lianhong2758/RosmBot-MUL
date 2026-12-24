package chatgpt

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
)

type toolResult struct {
	Text   string
	TaskID string
	Images [][]byte
}

type toolRoute struct {
	Definition toolDefinition
	Execute    func(context.Context, *rosm.Ctx, string) (toolResult, error)
}

type toolCatalog struct {
	Definitions []toolDefinition
	Routes      map[string]toolRoute
}

var localSchema = json.RawMessage(`{"type":"object","properties":{"args":{"type":"array","items":{"type":"string"}}},"required":["args"],"additionalProperties":false}`)

// 固定后缀保证清洗/截断名称后仍能区分不同服务和原始工具名。
func modelToolName(prefix, namespace, name string) string {
	raw := prefix + "_" + namespace + "_" + name
	var clean strings.Builder
	for _, r := range raw {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-' {
			clean.WriteRune(r)
		} else {
			clean.WriteByte('_')
		}
	}
	base := clean.String()
	if len(base) > 50 {
		base = base[:50]
	}
	sum := sha256.Sum256([]byte(prefix + "\x00" + namespace + "\x00" + name))
	return base + "_" + hex.EncodeToString(sum[:6])
}

func buildToolCatalog(ctx context.Context, caller *rosm.Ctx, cfg chatConfig) toolCatalog {
	catalog := toolCatalog{Routes: make(map[string]toolRoute)}
	if !cfg.Tools.Enabled {
		return catalog
	}
	add := func(route toolRoute) {
		name := route.Definition.Function.Name
		if _, exists := catalog.Routes[name]; exists {
			log.Warn("[chatgpt] duplicate tool name: ", name)
			return
		}
		catalog.Routes[name] = route
		catalog.Definitions = append(catalog.Definitions, route.Definition)
	}
	// 不把能自行访问宿主机的插件函数、外部服务与沙盒工具混用。
	addFileTools(caller, add)
	if !mcpTurn(caller) {
		return catalog
	}
	if extensionTurn(caller) {
		for _, tool := range localToolSnapshot() {
			if !slices.Contains(cfg.Tools.LocalAllow, tool.Name) || !rosm.HasFunc(tool.Name) || tool.authorize(caller) != nil {
				continue
			}
			add(toolRoute{
				Definition: toolDefinition{Type: "function", Function: functionDefinition{Name: modelToolName("local", "", tool.Name), Description: tool.Description, Parameters: localSchema}},
				Execute: func(ctx context.Context, caller *rosm.Ctx, arguments string) (toolResult, error) {
					if err := tool.authorize(caller); err != nil {
						return toolResult{}, err
					}
					var input struct {
						Args []any `json:"args"`
					}
					decoder := json.NewDecoder(strings.NewReader(arguments))
					decoder.DisallowUnknownFields()
					if err := decoder.Decode(&input); err != nil {
						return toolResult{}, fmt.Errorf("invalid args: %w", err)
					}
					if decoder.Decode(new(any)) != io.EOF || input.Args == nil {
						return toolResult{}, fmt.Errorf("expected one object with args as a string array")
					}
					args := make([]string, len(input.Args))
					for i, value := range input.Args {
						text, ok := value.(string)
						if !ok {
							return toolResult{}, fmt.Errorf("args[%d] must be a string", i)
						}
						args[i] = text
					}
					if tool.Prepare != nil {
						var err error
						args, err = tool.Prepare(caller, args)
						if err != nil {
							return toolResult{}, err
						}
					}
					if err := ctx.Err(); err != nil {
						return toolResult{}, err
					}
					values, err := rosm.CallFunc(tool.Name, args...)
					if err != nil {
						return toolResult{}, err
					}
					if err := ctx.Err(); err != nil {
						return toolResult{}, err
					}
					return localResult(values)
				},
			})
		}
	}
	seen := make(map[string]bool)
	for _, server := range cfg.MCPServers {
		if seen[server.Name] || server.Name == "" {
			log.Warn("[chatgpt] MCP server names must be unique and non-empty")
			continue
		}
		seen[server.Name] = true
		if !server.authorized(caller) {
			continue
		}
		if server.Transport == "builtin" {
			server.scope = ownerScope(caller)
		}
		timeout, cancel := context.WithTimeout(ctx, cfg.callTimeout())
		peer, tools, err := externalMCP.tools(timeout, server)
		cancel()
		if err != nil {
			log.Warnf("[chatgpt] MCP %s discovery failed: %v", server.Name, err)
			continue
		}
		for _, tool := range tools {
			if len(server.AllowedTools) > 0 && !slices.Contains(server.AllowedTools, tool.Name) {
				continue
			}
			add(toolRoute{
				Definition: toolDefinition{Type: "function", Function: functionDefinition{Name: modelToolName("mcp", server.Name, tool.Name), Description: tool.Description, Parameters: tool.InputSchema}},
				Execute: func(ctx context.Context, caller *rosm.Ctx, arguments string) (toolResult, error) {
					if !server.authorized(caller) {
						return toolResult{}, fmt.Errorf("MCP server requires bot master permission")
					}
					var object map[string]json.RawMessage
					if err := json.Unmarshal([]byte(arguments), &object); err != nil || object == nil {
						return toolResult{}, fmt.Errorf("MCP arguments must be a JSON object")
					}
					return peer.call(ctx, tool.Name, json.RawMessage(arguments))
				},
			})
		}
	}
	return catalog
}

func localResult(values []any) (toolResult, error) {
	result := toolResult{}
	normalized := make([]any, len(values))
	for i, value := range values {
		if data, ok := value.([]byte); ok && strings.HasPrefix(http.DetectContentType(data), "image/") {
			result.Images = append(result.Images, bytes.Clone(data))
			normalized[i] = map[string]any{"image": true, "bytes": len(data), "status": "sent to current conversation"}
		} else {
			normalized[i] = value
		}
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return toolResult{}, fmt.Errorf("tool result cannot be encoded as JSON: %w", err)
	}
	result.Text = string(data)
	return result, nil
}
