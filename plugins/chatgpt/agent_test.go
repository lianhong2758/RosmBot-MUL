package chatgpt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/message"
	_ "github.com/lianhong2758/RosmBot-MUL/plugins/public"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestAgentLocalToolsAndHistory(t *testing.T) {
	cfg := configSnapshot()
	cfg.Tools.LocalAllow = []string{"public.font.get"}
	cfg.MCPServers = nil
	catalog := buildToolCatalog(context.Background(), nil, cfg)
	if len(catalog.Definitions) != 1 {
		t.Fatal("local allow list not applied")
	}
	name := catalog.Definitions[0].Function.Name
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer test-key" {
			t.Error("configured endpoint or key was ignored")
		}
		var req chatGPTRequestBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			w.WriteHeader(500)
			return
		}
		if len(req.Tools) != 1 || req.Tools[0].Function.Name != name {
			t.Error("tools were not passed to the model")
		}
		w.Header().Set("Content-Type", "application/json")
		if requests.Add(1) == 1 {
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": nil, "tool_calls": []any{
					map[string]any{"id": "bad", "type": "function", "function": map[string]any{"name": "unauthorized", "arguments": "{}"}},
					map[string]any{"id": "font", "type": "function", "function": map[string]any{"name": name, "arguments": `{"args":["regular"]}`}},
				}}, "finish_reason": "tool_calls"}},
				"usage": map[string]int{"prompt_tokens": 2, "completion_tokens": 3, "total_tokens": 5},
			})
			return
		}
		if len(req.Messages) != 4 || req.Messages[1].ToolCalls[0].ID != "bad" || req.Messages[2].ToolCallID != "bad" || req.Messages[3].ToolCallID != "font" {
			t.Errorf("incomplete tool history: %+v", req.Messages)
		}
		if !strings.Contains(req.Messages[2].Content.(string), "unauthorized") || !strings.Contains(req.Messages[3].Content.(string), "regular.ttf") {
			t.Error("tool error/result not returned to model")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":" done "},"finish_reason":"stop"}],"usage":{"prompt_tokens":7,"completion_tokens":2,"total_tokens":9}}`))
	}))
	defer server.Close()
	cfg.ProxyURL = server.URL + "/v1/"
	cfg.Apikey = "test-key"
	result, err := runWithCatalog(context.Background(), nil, []chatMessage{{Role: "user", Content: "get font"}}, cfg, catalog)
	if err != nil {
		t.Fatal(err)
	}
	if result.Reply != "done" || result.Usage.TotalTokens != 14 || len(result.Messages) != 5 || requests.Load() != 2 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestLocalToolValidationAndIdentity(t *testing.T) {
	cfg := configSnapshot()
	cfg.MCPServers = nil
	cfg.Tools.LocalAllow = []string{"public.wallet.get", "public.wallet.add", "public.font.get"}
	caller := &rosm.Ctx{Being: &rosm.Being{User: &rosm.UserData{ID: "real-user"}}}
	catalog := buildToolCatalog(context.Background(), caller, cfg)
	if len(catalog.Definitions) != 2 {
		t.Fatal("master tool exposed to caller without master permission")
	}
	get := catalog.Routes[modelToolName("local", "", "public.wallet.get")]
	if _, err := get.Execute(context.Background(), caller, `{"args":["another-user"]}`); err == nil {
		t.Fatal("model could override actual user identity")
	}
	if _, err := get.Execute(context.Background(), caller, `{"args":[]}`); err != nil {
		t.Fatal(err)
	}
	font := catalog.Routes[modelToolName("local", "", "public.font.get")]
	for _, args := range []string{`{}`, `{"args":null}`, `{"args":[null]}`, `{"args":[3]}`, `{"args":["regular"],"other":true}`, `{"args":[]} {}`} {
		if _, err := font.Execute(context.Background(), caller, args); err == nil {
			t.Errorf("invalid arguments accepted: %s", args)
		}
	}
	if err := (LocalTool{Name: "x", Plugin: "unloaded"}).authorize(caller); err == nil {
		t.Fatal("unloaded plugin authorized")
	}
	cfg.Tools.Enabled = false
	if len(buildToolCatalog(context.Background(), caller, cfg).Definitions) != 0 {
		t.Fatal("tools did not disable")
	}
	nameA := modelToolName("mcp", "a.b", strings.Repeat("x", 100))
	nameB := modelToolName("mcp", "a_b", strings.Repeat("x", 100))
	if nameA == nameB || len(nameA) > 64 {
		t.Fatal("tool names collide or exceed model limits")
	}
}

func TestAgentLimitAndEmptyResponse(t *testing.T) {
	cfg := configSnapshot()
	cfg.Tools.MaxRounds = 1
	cfg.Tools.MaxCalls = 1
	var executions, requests atomic.Int32
	name := "counter"
	catalog := toolCatalog{Definitions: []toolDefinition{{Type: "function", Function: functionDefinition{Name: name, Parameters: localSchema}}}, Routes: map[string]toolRoute{
		name: {Execute: func(context.Context, *rosm.Ctx, string) (toolResult, error) {
			executions.Add(1)
			return toolResult{Text: "ok"}, nil
		}},
	}}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req chatGPTRequestBody
		_ = json.NewDecoder(r.Body).Decode(&req)
		if requests.Add(1) > 1 && req.ToolChoice != "none" {
			t.Error("tools were not disabled at limit")
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":null,"tool_calls":[{"id":"call","type":"function","function":{"name":"counter","arguments":"{}"}}]}}]}`))
	}))
	defer server.Close()
	cfg.ProxyURL = server.URL
	if _, err := runWithCatalog(context.Background(), nil, nil, cfg, catalog); err == nil {
		t.Fatal("unbounded tool loop accepted")
	}
	if executions.Load() != 1 || requests.Load() != 2 {
		t.Fatal("tool limits not enforced")
	}
	empty := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"choices":[]}`)) }))
	defer empty.Close()
	cfg.ProxyURL = empty.URL
	if _, err := completions(context.Background(), nil, cfg, nil, false); err == nil {
		t.Fatal("empty choices accepted")
	}
}

type toolTestBot struct {
	rosm.Boter
	master bool
	sent   []message.MessageSegment
}

func (bot *toolTestBot) OnlyMaster(*rosm.Ctx) bool { return bot.master }
func (bot *toolTestBot) BotSend(_ *rosm.Ctx, segments ...message.MessageSegment) rosm.H {
	bot.sent = append(bot.sent, segments...)
	return nil
}

func TestToolPermissionRecheck(t *testing.T) {
	plugin := rosm.Register(&rosm.PluginData{Name: t.Name()})
	// Listen 完成数据库建表后才开始接收 MULChan，因此用一次通道握手同步。
	go rosm.Listen()
	rosm.MULChan <- rosm.MUL{BotType: "test", BotID: "test"}
	bot := &toolTestBot{master: true}
	caller := &rosm.Ctx{Bot: bot, Being: &rosm.Being{GroupID: "test-room", User: &rosm.UserData{ID: "master"}}}
	if err := rosm.RegisterFunc(t.Name(), func([]string) ([]any, error) { return []any{"ok"}, nil }); err != nil {
		t.Fatal(err)
	}
	if err := RegisterLocalTool(LocalTool{Name: t.Name(), Description: "test tool", Plugin: plugin.Name, MasterOnly: true}); err != nil {
		t.Fatal(err)
	}
	cfg := configSnapshot()
	cfg.MCPServers = nil
	cfg.Tools.LocalAllow = []string{t.Name()}
	catalog := buildToolCatalog(context.Background(), caller, cfg)
	if len(catalog.Definitions) != 1 {
		t.Fatal("enabled plugin was not exposed")
	}
	route := catalog.Routes[catalog.Definitions[0].Function.Name]
	bot.master = false
	if _, err := route.Execute(context.Background(), caller, `{"args":[]}`); err == nil {
		t.Fatal("lost master permission was not rechecked")
	}
	bot.master = true
	if err := rosm.PluginDB.InsertOff(plugin.Name, tool.MergePadString(caller.Being.GroupID, caller.Being.GuildID), true); err != nil {
		t.Fatal(err)
	}
	if _, err := route.Execute(context.Background(), caller, `{"args":[]}`); err == nil {
		t.Fatal("disabled plugin was still executable")
	}
	if len(buildToolCatalog(context.Background(), caller, cfg).Definitions) != 0 {
		t.Fatal("disabled plugin remained in catalog")
	}
}

func TestAgentMCPAndLocalRouting(t *testing.T) {
	remoteServer := testMCPServer()
	remoteServer.AddTool(&mcp.Tool{Name: "picture", Description: "return image", InputSchema: json.RawMessage(`{"type":"object"}`)}, func(context.Context, *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.ImageContent{Data: []byte{1, 2, 3}, MIMEType: "image/png"}}}, nil
	})
	remote := httptest.NewServer(mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return remoteServer }, nil))
	defer remote.Close()
	old := externalMCP
	externalMCP = &mcpManager{}
	defer func() { _ = externalMCP.close(); externalMCP = old }()
	cfg := configSnapshot()
	cfg.Tools.LocalAllow = []string{"public.font.get"}
	cfg.MCPServers = []MCPServerConfig{{Name: "remote", Transport: "streamable_http", URL: remote.URL, AllowedTools: []string{"echo", "picture"}}}
	var rounds atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request chatGPTRequestBody
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if len(request.Tools) != 3 {
			t.Error("local or remote tool whitelist was not applied")
		}
		if rounds.Add(1) == 1 {
			calls := []map[string]any{}
			for i, item := range []struct{ name, args string }{
				{modelToolName("local", "", "public.font.get"), `{"args":["regular"]}`},
				{modelToolName("mcp", "remote", "echo"), `{"city":"上海"}`},
				{modelToolName("mcp", "remote", "picture"), `{}`},
			} {
				calls = append(calls, map[string]any{"id": fmt.Sprint(i), "type": "function", "function": map[string]string{"name": item.name, "arguments": item.args}})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": nil, "tool_calls": calls}}}})
			return
		}
		if len(request.Messages) != 5 || !strings.Contains(request.Messages[3].Content.(string), "上海") || !strings.Contains(request.Messages[4].Content.(string), "image/png") {
			t.Errorf("remote tool results missing: %+v", request.Messages)
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"all done"}}]}`))
	}))
	defer model.Close()
	cfg.ProxyURL = model.URL
	bot := &toolTestBot{}
	caller := &rosm.Ctx{Bot: bot, Being: &rosm.Being{User: &rosm.UserData{ID: "user"}}}
	result, err := runAgent(context.Background(), caller, []chatMessage{{Role: "user", Content: "use tools"}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if result.Reply != "all done" || len(bot.sent) != 1 || bot.sent[0].Type != "image" {
		t.Fatalf("end-to-end routing/image delivery failed: %+v %+v", result, bot.sent)
	}
}
