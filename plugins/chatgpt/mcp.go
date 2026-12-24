package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (server MCPServerConfig) authorized(ctx *rosm.Ctx) bool {
	return mcpTurn(ctx) && (server.scope == "" || server.scope == ownerScope(ctx))
}

type mcpManager struct {
	mu     sync.Mutex
	peers  map[string]*mcpPeer
	closed bool
}

type mcpPeer struct {
	gate     chan struct{}
	config   MCPServerConfig
	session  *mcp.ClientSession
	builtin  *mcp.Server
	done     chan struct{}
	dirty    atomic.Bool
	listed   time.Time
	toolList []*mcp.Tool
	closed   bool
}

var externalMCP = &mcpManager{peers: make(map[string]*mcpPeer)}

func (manager *mcpManager) tools(ctx context.Context, server MCPServerConfig) (*mcpPeer, []*mcp.Tool, error) {
	manager.mu.Lock()
	if manager.closed {
		manager.mu.Unlock()
		return nil, nil, fmt.Errorf("MCP manager is closed")
	}
	key := fmt.Sprintf("%q:%s", server.Name, server.scope)
	peer := manager.peers[key]
	if peer == nil {
		if manager.peers == nil {
			manager.peers = make(map[string]*mcpPeer)
		}
		peer = &mcpPeer{config: server, gate: make(chan struct{}, 1)}
		manager.peers[key] = peer
	}
	manager.mu.Unlock()
	tools, err := peer.tools(ctx)
	return peer, tools, err
}

// 等待同一服务的上一个操作时，也遵守当前请求的取消和期限。
func (peer *mcpPeer) lock(ctx context.Context) error {
	select {
	case peer.gate <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (peer *mcpPeer) unlock() { <-peer.gate }

func (peer *mcpPeer) connect(ctx context.Context) error {
	if peer.closed {
		return fmt.Errorf("MCP connection is closed")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if peer.session != nil {
		select {
		case <-peer.done:
			_ = peer.session.Close()
			peer.session = nil
		default:
			return nil
		}
	}
	var transport mcp.Transport
	var local *mcp.ServerSession
	switch peer.config.Transport {
	case "builtin":
		if peer.builtin == nil {
			server, err := newBuiltin(peer.config)
			if err != nil {
				return err
			}
			peer.builtin = server
		}
		clientSide, serverSide := mcp.NewInMemoryTransports()
		ss, err := peer.builtin.Connect(context.Background(), serverSide, nil)
		if err != nil {
			return err
		}
		local = ss
		transport = clientSide
	case "stdio":
		if peer.config.Command == "" {
			return fmt.Errorf("stdio command is required")
		}
		// CommandContext 不使用单次请求的 ctx，避免请求结束杀死复用进程。
		cmd := exec.Command(peer.config.Command, peer.config.Args...)
		cmd.Dir = peer.config.Dir
		cmd.Env = os.Environ()
		for key, value := range peer.config.Env {
			cmd.Env = append(cmd.Env, key+"="+os.ExpandEnv(value))
		}
		cmd.Stderr = os.Stderr
		hideMCPWindow(cmd)
		transport = &mcp.CommandTransport{Command: cmd, TerminateDuration: time.Second}
	case "streamable_http":
		endpoint := os.ExpandEnv(peer.config.URL)
		u, err := url.Parse(endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return fmt.Errorf("MCP URL must be an http(s) URL")
		}
		transport = &mcp.StreamableClientTransport{
			Endpoint: endpoint,
			HTTPClient: &http.Client{
				Transport: mcpHeaders{Headers: peer.config.Headers},
				CheckRedirect: func(req *http.Request, via []*http.Request) error {
					if len(via) >= 10 {
						return fmt.Errorf("MCP redirect limit reached")
					}
					if req.URL.Scheme != u.Scheme || req.URL.Host != u.Host {
						return fmt.Errorf("MCP cross-origin redirect rejected")
					}
					return nil
				},
			},
		}
	default:
		return fmt.Errorf("unknown MCP transport %q", peer.config.Transport)
	}
	client := mcp.NewClient(&mcp.Implementation{Name: "RosmBot-MUL", Version: "1.0.0"}, &mcp.ClientOptions{
		ToolListChangedHandler: func(context.Context, *mcp.ToolListChangedRequest) { peer.dirty.Store(true) },
	})
	session, err := client.Connect(ctx, transport, nil)
	if err != nil {
		if local != nil {
			_ = local.Close()
		}
		return err
	}
	peer.session = session
	peer.done = make(chan struct{})
	done := peer.done
	go func() { _ = session.Wait(); close(done) }()
	peer.dirty.Store(true)
	return nil
}

func (peer *mcpPeer) tools(ctx context.Context) ([]*mcp.Tool, error) {
	if err := peer.lock(ctx); err != nil {
		return nil, err
	}
	defer peer.unlock()
	if err := peer.connect(ctx); err != nil {
		return nil, err
	}
	if peer.dirty.Swap(false) || time.Since(peer.listed) >= time.Minute {
		tools := make([]*mcp.Tool, 0)
		// SDK 的迭代器会处理 tools/list 的全部分页。
		for tool, err := range peer.session.Tools(ctx, nil) {
			if err != nil {
				peer.dirty.Store(true)
				_ = peer.session.Close()
				peer.session = nil
				return nil, err
			}
			tools = append(tools, tool)
		}
		peer.toolList = tools
		peer.listed = time.Now()
	}
	return append([]*mcp.Tool(nil), peer.toolList...), nil
}

func (peer *mcpPeer) call(ctx context.Context, name string, args json.RawMessage) (toolResult, error) {
	if err := peer.lock(ctx); err != nil {
		return toolResult{}, err
	}
	defer peer.unlock()
	if err := peer.connect(ctx); err != nil {
		return toolResult{}, err
	}
	result, err := peer.session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		// 不重放失败的调用：远端可能已经完成写操作。
		_ = peer.session.Close()
		peer.session = nil
		return toolResult{}, err
	}
	out, err := mcpResult(result)
	if err == nil && !result.IsError && peer.config.Transport == "builtin" && peer.config.Name == "sequentialthinking" {
		data, _ := result.StructuredContent.(map[string]any)
		if id, ok := data["sessionId"].(string); ok && len(id) <= 256 {
			out.TaskID = id
		}
	}
	return out, err
}

func mcpResult(result *mcp.CallToolResult) (toolResult, error) {
	if result == nil {
		return toolResult{}, fmt.Errorf("MCP returned an empty result")
	}
	normalized := toolResult{}
	content := make([]any, 0, len(result.Content))
	for _, item := range result.Content {
		if image, ok := item.(*mcp.ImageContent); ok {
			normalized.Images = append(normalized.Images, image.Data)
			content = append(content, map[string]any{"type": "image", "mimeType": image.MIMEType, "status": "sent to current conversation"})
		} else {
			content = append(content, item)
		}
	}
	data, err := json.Marshal(map[string]any{"isError": result.IsError, "content": content, "structuredContent": result.StructuredContent})
	if err != nil {
		return toolResult{}, fmt.Errorf("MCP result encoding failed: %w", err)
	}
	normalized.Text = string(data)
	return normalized, nil
}

type mcpHeaders struct{ Headers map[string]string }

func (transport mcpHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	for key, value := range transport.Headers {
		clone.Header.Set(key, os.ExpandEnv(value))
	}
	return http.DefaultTransport.RoundTrip(clone)
}

func (manager *mcpManager) close() error {
	manager.mu.Lock()
	manager.closed = true
	peers := make([]*mcpPeer, 0, len(manager.peers))
	for _, peer := range manager.peers {
		peers = append(peers, peer)
	}
	manager.mu.Unlock()
	var failures []error
	for _, peer := range peers {
		_ = peer.lock(context.Background())
		peer.closed = true
		if peer.session != nil {
			failures = append(failures, peer.session.Close())
			peer.session = nil
		}
		peer.unlock()
	}
	return errors.Join(failures...)
}

// CloseMCP 在主进程退出时关闭连接和 stdio 子进程，可以重复调用。
func CloseMCP() error { return externalMCP.close() }
