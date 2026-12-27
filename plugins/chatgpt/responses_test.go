package chatgpt

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/tools"
)

func TestResponsesTools(t *testing.T) {
	dir := t.TempDir()
	old := toolkit
	var err error
	toolkit, err = tools.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { toolkit.Close(); toolkit = old }()
	if err := os.WriteFile(filepath.Join(dir, "sample.txt"), []byte("tag-739"), 0600); err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Input []struct {
				Type, Output, Content string
				CallID                string `json:"call_id"`
			}
			Tools []struct{ Type, Name string }
		}
		if r.URL.Path != "/v1/responses" || json.NewDecoder(r.Body).Decode(&req) != nil || len(req.Input) == 0 {
			t.Error("invalid request")
			return
		}
		last := req.Input[len(req.Input)-1]
		if last.Content == "ordinary" {
			if len(req.Tools) > 0 {
				t.Error("ordinary user received tools")
			}
		} else {
			web, read, fetch := false, false, false
			for _, tool := range req.Tools {
				web = web || tool.Type == "web_search"
				read = read || tool.Name == "Read"
				fetch = fetch || tool.Name == "WebFetch"
				if tool.Name == "WebSearch" {
					t.Error("legacy search enabled")
				}
			}
			if !web || !read || !fetch {
				t.Error("missing tools")
			}
			if last.Content == "master" {
				fmt.Fprint(w, `{"status":"completed","output":[{"type":"reasoning","encrypted_content":"test"},{"type":"web_search_call","status":"completed"},{"type":"function_call","name":"Read","call_id":"a","arguments":"{\"file_path\":\"sample.txt\"}"}],"usage":{"input_tokens":10,"output_tokens":2}}`)
				return
			}
			if len(req.Input) != 5 || req.Input[1].Type != "reasoning" || req.Input[2].Type != "web_search_call" || last.Type != "function_call_output" || last.CallID != "a" || !strings.Contains(last.Output, "tag-739") {
				t.Error("missing tool context")
			}
		}
		fmt.Fprint(w, `{"status":"completed","output":[{"type":"message","content":[{"type":"output_text","text":"ok"}]}],"usage":{"input_tokens":20,"output_tokens":4}}`)
	}))
	defer server.Close()
	c := cfg
	c.ProxyURL = server.URL
	c.Apikey = "test"
	var u tokenUsage
	ctx := context.WithValue(t.Context(), usageKey{}, &u)
	if got, err := run(ctx, c, nil, text("user", "master"), true); err != nil || got != "ok" || u != (tokenUsage{Input: 30, Output: 6}) {
		t.Fatal(got, err, u)
	}
	if _, err := run(t.Context(), c, nil, text("user", "ordinary"), false); err != nil {
		t.Fatal(err)
	}
}
