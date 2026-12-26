package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"trpc.group/trpc-go/trpc-agent-go/tool"
	"trpc.group/trpc-go/trpc-agent-go/tool/claudecode"
)

var workspace string
var toolkit tool.ToolSet
var functions map[string]tool.CallableTool
var definitions []any

func initTools(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	set, err := claudecode.NewToolSet(claudecode.WithBaseDir(dir), claudecode.WithMaxFileSize(1<<20))
	if err != nil {
		return err
	}
	workspace = dir
	toolkit = set
	functions = map[string]tool.CallableTool{}
	definitions = nil
	for _, t := range set.Tools(context.Background()) {
		d := t.Declaration()
		switch d.Name {
		case "Read", "Write", "Edit", "Glob", "Grep", "WebSearch", "Bash":
		default:
			continue
		}
		fn, ok := t.(tool.CallableTool)
		if !ok {
			continue
		}
		functions[d.Name] = fn
		definitions = append(definitions, map[string]any{"type": "function", "function": map[string]any{"name": d.Name, "description": d.Description, "parameters": d.InputSchema}})
	}
	return nil
}

type call struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}
type msg struct {
	Role      string `json:"role"`
	Content   string `json:"content"`
	Calls     []call `json:"tool_calls,omitempty"`
	ToolID    string `json:"tool_call_id,omitempty"`
	Reasoning string `json:"reasoning_content,omitempty"`
}

func text(role, s string) msg { return msg{Role: role, Content: s} }

var errContextOverflow = errors.New("上下文超限，请缩短消息或预设")
var client = &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func request(ctx context.Context, c config, path string, body, out any) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	if c.Apikey == "" {
		return errors.New("请主人先设置 OpenAI apikey")
	}
	base := strings.TrimRight(c.ProxyURL, "/")
	if !strings.HasSuffix(base, "/v1") {
		base += "/v1"
	}
	method := http.MethodGet
	var payload io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return errors.New("请求编码失败")
		}
		payload = bytes.NewReader(b)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, payload)
	if err != nil {
		return errors.New("API 地址无效")
	}
	req.Header.Set("Authorization", "Bearer "+c.Apikey)
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		return errors.New("API 请求失败或超时")
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 8192))
		s := strings.ToLower(string(b))
		if res.StatusCode == 413 || strings.Contains(s, "context_length_exceeded") || strings.Contains(s, "maximum context length") {
			return errContextOverflow
		}
		return fmt.Errorf("API 请求失败（HTTP %d）", res.StatusCode)
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(out) != nil {
		return errors.New("API 返回格式错误")
	}
	return nil
}

type usageKey struct{}
type tokenUsage struct {
	Input   int64
	Output  int64
	missing bool
}

func complete(ctx context.Context, c config, messages []msg, tools bool) (msg, error) {
	body := map[string]any{"model": c.Mode, "reasoning_effort": c.DefaultEffort, "messages": messages}
	if tools {
		body["tools"] = definitions
	}
	var res struct {
		Choices []struct{ Message msg }
		Usage   *struct {
			Input  *int64 `json:"prompt_tokens"`
			Output *int64 `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := request(ctx, c, "/chat/completions", body, &res); err != nil {
		return msg{}, err
	}
	// 同一轮的摘要、工具调用和最终回答共用计数器。
	if total, ok := ctx.Value(usageKey{}).(*tokenUsage); ok {
		if res.Usage == nil || res.Usage.Input == nil || res.Usage.Output == nil {
			total.missing = true
		} else {
			total.Input += *res.Usage.Input
			total.Output += *res.Usage.Output
		}
	}
	if len(res.Choices) == 0 {
		return msg{}, errors.New("模型未返回结果")
	}
	return res.Choices[0].Message, nil
}
func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
func execute(ctx context.Context, fn tool.CallableTool, args string) string {
	timeout := 30 * time.Second
	if fn.Declaration().Name == "Bash" {
		timeout = bashTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	if ctx.Err() != nil {
		return "已取消"
	}
	if fn.Declaration().Name == "Bash" {
		return bash(ctx, args)
	}
	result, err := fn.Call(ctx, []byte(args))
	if err != nil {
		return "工具执行失败，请检查参数、路径或网络"
	}
	b, err := json.Marshal(result)
	if err != nil {
		return "工具结果编码失败"
	}
	if len(b) > 16000 {
		return clip(string(b), 16000) + "…（结果已截断）"
	}
	return string(b)
}
func run(ctx context.Context, c config, history []msg, q string, master bool) (string, error) {
	messages := append(history, text("user", q))
	budget := 16
	for i := 0; i < 9; i++ {
		enabled := master && i < 8 && budget > 0
		m, err := complete(ctx, c, messages, enabled)
		if err != nil {
			// 已执行过工具时不能自动重放，否则可能重复写文件。
			if i > 0 && errors.Is(err, errContextOverflow) {
				return "", errors.New("工具结果超过模型上限，请缩小查询范围")
			}
			return "", err
		}
		if len(m.Calls) == 0 {
			if strings.TrimSpace(m.Content) == "" {
				return "", errors.New("模型返回空消息")
			}
			return m.Content, nil
		}
		if !enabled || len(m.Calls) > budget {
			return "", errors.New("没有工具权限或调用次数超限")
		}
		messages = append(messages, m)
		for _, tc := range m.Calls {
			fn, ok := functions[tc.Function.Name]
			if !ok || tc.ID == "" {
				return "", errors.New("未授权的工具调用")
			}
			if err := authorize(ctx, tc.Function.Name, tc.Function.Arguments); err != nil {
				return "", err
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			budget--
			output := execute(ctx, fn, tc.Function.Arguments)
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			messages = append(messages, msg{Role: "tool", ToolID: tc.ID, Content: output})
		}
	}
	return "", errors.New("工具调用轮数超限")
}
