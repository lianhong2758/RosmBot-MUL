package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/tools"
)

var toolkit *tools.Registry

type inputPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL string `json:"image_url,omitempty"`
	FileURL  string `json:"file_url,omitempty"`
}

type msg struct {
	Search      bool        `json:"-"`
	Attachments []inputPart `json:"-"`
	Role        string      `json:"role"`
	Content     string      `json:"content"`
}

type responseItem struct {
	Type      string
	Name      string
	ID        string `json:"call_id"`
	Arguments string
	Content   []struct{ Type, Text string }
}

type responseTurn struct {
	Content string
	Calls   []responseItem
	Items   []json.RawMessage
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

func complete(ctx context.Context, c config, input []any, definitions []any) (responseTurn, error) {
	body := map[string]any{
		"model": c.Mode, "input": input, "store": false,
		"reasoning": map[string]string{"effort": c.DefaultEffort},
	}
	if len(definitions) > 0 {
		body["tools"] = definitions
		body["include"] = []string{"reasoning.encrypted_content"}
	}
	var res struct {
		Status string
		Output []json.RawMessage
		Usage  *struct {
			Input  *int64 `json:"input_tokens"`
			Output *int64 `json:"output_tokens"`
		}
	}
	if err := request(ctx, c, "/responses", body, &res); err != nil {
		return responseTurn{}, err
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
	if res.Status != "completed" {
		return responseTurn{}, errors.New("模型响应未完成")
	}
	turn := responseTurn{Items: res.Output}
	var parts []string
	for _, raw := range res.Output {
		var item responseItem
		if err := json.Unmarshal(raw, &item); err != nil {
			return responseTurn{}, errors.New("模型输出格式错误")
		}
		switch item.Type {
		case "function_call":
			turn.Calls = append(turn.Calls, item)
		case "message":
			for _, part := range item.Content {
				if part.Type == "output_text" {
					parts = append(parts, part.Text)
				}
			}
		}
	}
	turn.Content = strings.Join(parts, "\n")
	return turn, nil
}
func (m msg) input(images *[]string) any {
	if len(m.Attachments) == 0 {
		return m
	}
	parts := make([]inputPart, 0, len(m.Attachments)+1)
	if m.Content != "" {
		parts = append(parts, inputPart{Type: "input_text", Text: m.Content})
	}
	for _, part := range m.Attachments {
		if images != nil && m.Role == "user" && part.Type == "input_image" {
			*images = append(*images, part.ImageURL)
			parts = append(parts, inputPart{Type: "input_text", Text: fmt.Sprintf("[image:%d]", len(*images))})
		}
		parts = append(parts, part)
	}
	return map[string]any{"role": m.Role, "content": parts}
}

func run(ctx context.Context, c config, history []msg, q msg, master bool) (string, error) {
	messages := make([]any, 0, len(history)+1)
	// 按实际提交的顺序编号，历史被压缩后不会引用已经移除的附件。
	var images []string
	var refs *[]string
	if master {
		refs = &images
	}
	for _, m := range history {
		messages = append(messages, m.input(refs))
	}
	messages = append(messages, q.input(refs))
	if len(images) > 0 {
		ctx = tools.WithImages(ctx, images)
	}
	var definitions []any
	if master {
		definitions = toolkit.Definitions(c.WebSearch == "auto" || c.WebSearch == "manual" && q.Search)
	}
	budget := 16
	for i := 0; i < 9; i++ {
		if i >= 8 || budget == 0 {
			definitions = nil
		}
		m, err := complete(ctx, c, messages, definitions)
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
		if len(definitions) == 0 || len(m.Calls) > budget {
			return "", errors.New("没有工具权限或调用次数超限")
		}
		// 不依赖服务端保存对话，按原顺序回传搜索、推理及函数调用项。
		for _, raw := range m.Items {
			messages = append(messages, raw)
		}
		for _, tc := range m.Calls {
			if tc.ID == "" {
				return "", errors.New("工具调用缺少 ID")
			}
			ask, _ := ctx.Value(approvalKey{}).(approval)
			budget--
			output, err := toolkit.Execute(ctx, tc.Name, tc.Arguments, ask)
			if err != nil {
				return "", err
			}
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			messages = append(messages, map[string]string{"type": "function_call_output", "call_id": tc.ID, "output": output})
		}
	}
	return "", errors.New("工具调用轮数超限")
}
