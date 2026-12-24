package chatgpt

import (
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"strings"
	"testing"
)

type builtinTestBot struct {
	rosm.Bot
	card rosm.BotCard
}

func (b *builtinTestBot) Card() *rosm.BotCard         { return &b.card }
func (b *builtinTestBot) OnlyMaster(c *rosm.Ctx) bool { return c.User.ID == "a" || c.User.ID == "b" }

func TestBuiltinMCP(t *testing.T) {
	t.Chdir(t.TempDir())
	saved := externalMCP
	externalMCP = &mcpManager{}
	defer func() { CloseMCP(); externalMCP = saved }()
	b := &builtinTestBot{}
	b.card.BotType = "OneBot V11"
	b.card.BotID = "test"
	c := &rosm.Ctx{Bot: b}
	c.User.ID = "a"
	c.Text = "// test"
	c.PlatformType = "group"
	c.Raw = struct{}{}
	cfg := configSnapshot()
	catalog := func() toolCatalog { return buildToolCatalog(t.Context(), c, cfg) }
	routes := catalog().Routes
	if len(routes) != 12 {
		t.Fatalf("tools %d", len(routes))
	}
	call := func(server, tool, args string) string {
		t.Helper()
		route, ok := routes[modelToolName("mcp", server, tool)]
		if !ok {
			t.Fatal(tool)
		}
		r, e := route.Execute(t.Context(), c, args)
		if e != nil || !strings.Contains(r.Text, `"isError":false`) {
			t.Fatalf("%s %v %s", tool, e, r.Text)
		}
		if server == "sequentialthinking" && r.TaskID != "demo" {
			t.Fatalf("missing task ID: %s %s", tool, r.Text)
		}
		return r.Text
	}
	call("memory", "create_entities", `{"entities":[{"name":"test","entityType":"project","observations":["violet"]}]}`)
	call("sequentialthinking", "start_thinking", `{"problem":"plan","sessionId":"demo"}`)
	call("sequentialthinking", "continue_thinking", `{"sessionId":"demo","thought":"verify build"}`)
	if !strings.Contains(call("sequentialthinking", "review_thinking", `{"sessionId":"demo"}`), "verify build") {
		t.Fatal("review")
	}
	if !strings.Contains(contextPrompt(c, cfg, nil, "test"), "violet") {
		t.Fatal("group auto recall")
	}
	c.User.ID = "guest"
	if contextPrompt(c, cfg, nil, "test") != "test" {
		t.Fatal("guest group recall")
	}
	c.User.ID = "a"
	c.PlatformType = "guild"
	if contextPrompt(c, cfg, nil, "test") != "test" {
		t.Fatal("guild auto recall")
	}
	c.PlatformType = "group"
	if !strings.Contains(contextPrompt(c, cfg, []turnPair{{taskID: "demo"}}, "continue"), "demo") {
		t.Fatal("task context")
	}
	if err := CloseMCP(); err != nil {
		t.Fatal(err)
	}
	externalMCP = &mcpManager{}
	c.PlatformType = "private"
	c.IsPrivate = true
	routes = catalog().Routes
	if !strings.Contains(call("memory", "search_nodes", `{"query":"test"}`), "violet") {
		t.Fatal("restart")
	}
	if !strings.Contains(contextPrompt(c, cfg, nil, "what is test?"), "violet") {
		t.Fatal("private recall")
	}
	if contextPrompt(c, cfg, nil, "weather") != "weather" {
		t.Fatal("irrelevant recall")
	}
	c.User.ID = "b"
	if contextPrompt(c, cfg, nil, "test") != "test" {
		t.Fatal("memory leaked")
	}
	if _, err := routes[modelToolName("mcp", "memory", "read_graph")].Execute(t.Context(), c, "{}"); err == nil {
		t.Fatal("cross-owner access")
	}
	routes = catalog().Routes
	if strings.Contains(call("memory", "read_graph", "{}"), "violet") {
		t.Fatal("leak")
	}
	c.User.ID = "guest"
	if len(catalog().Routes) != 0 {
		t.Fatal("guest MCP")
	}
	c.Text = "//文件 list"
	if len(catalog().Routes) != 3 {
		t.Fatal("sandbox")
	}
}
