package tools

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"time"
	"unicode/utf8"

	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/claudecode"
)

type Registry struct {
	set           tool.ToolSet
	workspace     string
	functions     map[string]tool.CallableTool
	functionsOnly []any
	withSearch    []any
}

func (r *Registry) Close() error { return r.set.Close() }

func New(dir string) (*Registry, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	set, err := claudecode.NewToolSet(claudecode.WithBaseDir(dir), claudecode.WithMaxFileSize(1<<20))
	if err != nil {
		return nil, err
	}
	r := &Registry{workspace: dir}
	r.set = set
	r.functions = map[string]tool.CallableTool{}

	for _, t := range set.Tools(context.Background()) {
		d := t.Declaration()
		switch d.Name {
		case "Read", "Write", "Edit", "Glob", "Grep", "Bash", "WebFetch":
		default:
			continue
		}
		fn, ok := t.(tool.CallableTool)
		if !ok {
			continue
		}
		if d.Name == "WebFetch" {
			fn = webFetch{fn}
		}
		r.register(fn)
	}
	r.register(sendMedia{workspace: dir})
	r.withSearch = append([]any{map[string]any{"type": "web_search", "external_web_access": true}}, r.functionsOnly...)
	return r, nil
}

func (r *Registry) Definitions(webSearch bool) []any {
	if webSearch {
		return r.withSearch
	}
	return r.functionsOnly
}

// register 在初始化时同时登记本地执行器和 Responses API 工具声明。
func (r *Registry) register(fn tool.CallableTool) {
	d := fn.Declaration()
	r.functions[d.Name] = fn
	r.functionsOnly = append(r.functionsOnly, map[string]any{
		"type": "function", "name": d.Name, "description": d.Description,
		"parameters": d.InputSchema, "strict": false,
	})
}

// Clip 按字节限制文本，保留完整的 UTF-8 字符。
func Clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
func (r *Registry) Execute(ctx context.Context, name, args string, ask func(context.Context, string) error) (string, error) {
	fn, ok := r.functions[name]
	if !ok {
		return "", errors.New("未授权的工具调用")
	}
	if err := authorize(ctx, name, args, ask); err != nil {
		return "", err
	}
	timeout := 30 * time.Second
	if name == "Bash" {
		timeout = bashTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if name == "Bash" {
		return bash(ctx, r.workspace, args), nil
	}
	result, err := fn.Call(ctx, []byte(args))
	if errors.Is(err, errPrivateAddress) {
		return errPrivateAddress.Error(), nil
	}
	if err != nil {
		return "工具执行失败，请检查参数、路径或网络", nil
	}
	b, err := json.Marshal(result)
	if err != nil {
		return "工具结果编码失败", nil
	}
	if len(b) > 16000 {
		return Clip(string(b), 16000) + "…（结果已截断）", nil
	}
	return string(b), nil
}
