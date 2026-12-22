package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func testMCPServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, &mcp.ServerOptions{PageSize: 1})
	for _, name := range []string{"echo", "other"} {
		server.AddTool(&mcp.Tool{Name: name, Description: "echo input", InputSchema: json.RawMessage(`{"type":"object","properties":{"city":{"type":"string"}},"required":["city"]}`)}, func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			var input struct {
				City string `json:"city"`
			}
			if err := json.Unmarshal(req.Params.Arguments, &input); err != nil {
				return nil, err
			}
			if input.City == "slow" {
				<-ctx.Done()
				return nil, ctx.Err()
			}
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: input.City + os.Getenv("ROSM_MCP_TEST_VALUE")}}, StructuredContent: map[string]any{"city": input.City}, IsError: input.City == "error"}, nil
		})
	}
	return server
}

func TestMCPHTTP(t *testing.T) {
	server := testMCPServer()
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil)
	var initializations atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("missing configured MCP header")
		}
		if r.Method == http.MethodPost && r.Header.Get("Mcp-Session-Id") == "" {
			initializations.Add(1)
		}
		handler.ServeHTTP(w, r)
	}))
	manager := &mcpManager{}
	defer remote.Close()
	defer manager.close()
	t.Setenv("ROSM_MCP_TOKEN", "test-token")
	config := MCPServerConfig{Name: "weather", Transport: "streamable_http", URL: remote.URL, Headers: map[string]string{"Authorization": "Bearer ${ROSM_MCP_TOKEN}"}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	peer, tools, err := manager.tools(ctx, config)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 2 {
		t.Fatalf("pagination lost tools: %d", len(tools))
	}
	// 发现请求取消后，同一连接仍应能执行后续调用。
	result, err := peer.call(context.Background(), "echo", json.RawMessage(`{"city":"上海"}`))
	if err != nil || !strings.Contains(result.Text, "上海") {
		t.Fatalf("raw arguments/result: %+v %v", result, err)
	}
	if initializations.Load() != 1 {
		t.Fatal("connection was not reused")
	}
	result, err = peer.call(context.Background(), "echo", json.RawMessage(`{"city":"error"}`))
	if err != nil || !strings.Contains(result.Text, `"isError":true`) {
		t.Fatal("MCP isError was lost")
	}
	ctx, cancel = context.WithTimeout(context.Background(), 40*time.Millisecond)
	_, err = peer.call(ctx, "echo", json.RawMessage(`{"city":"slow"}`))
	cancel()
	if err == nil {
		t.Fatal("call timeout ignored")
	}
	if _, err := peer.call(context.Background(), "echo", json.RawMessage(`{"city":"reconnected"}`)); err != nil {
		t.Fatal(err)
	}
	if initializations.Load() < 2 {
		t.Fatal("failed connection was not replaced")
	}
	if err := manager.close(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := manager.tools(context.Background(), config); err == nil {
		t.Fatal("closed manager reconnected")
	}
}

func TestMCPStdioHelper(t *testing.T) {
	if os.Getenv("ROSM_MCP_TEST_HELPER") != "1" {
		return
	}
	if err := testMCPServer().Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}

func TestMCPStdio(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	manager := &mcpManager{}
	defer manager.close()
	cfg := MCPServerConfig{Name: "stdio", Transport: "stdio", Command: executable, Args: []string{"-test.run=^TestMCPStdioHelper$"}, Dir: t.TempDir(), Env: map[string]string{"ROSM_MCP_TEST_HELPER": "1", "ROSM_MCP_TEST_VALUE": "-from-env"}}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	peer, tools, err := manager.tools(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(tools) != 2 {
		t.Fatal("stdio pagination failed")
	}
	result, err := peer.call(ctx, "echo", json.RawMessage(`{"city":"stdio"}`))
	if err != nil || !strings.Contains(result.Text, "stdio-from-env") {
		t.Fatalf("stdio command/environment: %+v %v", result, err)
	}
}

func TestMCPQueuedCallTimeout(t *testing.T) {
	started := make(chan struct{})
	server := testMCPServer()
	server.AddTool(&mcp.Tool{Name: "wait", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(ctx context.Context, _ *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, nil))
	defer remote.Close()
	manager := &mcpManager{}
	defer manager.close()
	peer, _, err := manager.tools(context.Background(), MCPServerConfig{Name: "wait", Transport: "streamable_http", URL: remote.URL})
	if err != nil {
		t.Fatal(err)
	}
	first, cancelFirst := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelFirst()
	finished := make(chan struct{})
	go func() { defer close(finished); _, _ = peer.call(first, "wait", json.RawMessage(`{}`)) }()
	select {
	case <-started:
	case <-first.Done():
		t.Fatal("first call did not start")
	}
	queued, cancelQueued := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancelQueued()
	if _, err := peer.call(queued, "echo", json.RawMessage(`{"city":"queued"}`)); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("queued timeout not honored: %v", err)
	}
	cancelFirst()
	select {
	case <-finished:
	case <-time.After(time.Second):
		t.Fatal("in-flight call was not cancelled")
	}
}

func TestMCPHeadersDoNotFollowCrossOriginRedirect(t *testing.T) {
	var leaked atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { leaked.Store(true); w.WriteHeader(500) }))
	defer target.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	manager := &mcpManager{}
	defer manager.close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _, err := manager.tools(ctx, MCPServerConfig{Name: "redirect", Transport: "streamable_http", URL: redirect.URL, Headers: map[string]string{"Authorization": "Bearer private"}})
	if err == nil || leaked.Load() {
		t.Fatal("configured credentials followed a cross-origin redirect")
	}
}
