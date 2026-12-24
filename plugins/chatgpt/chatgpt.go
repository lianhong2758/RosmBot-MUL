package chatgpt

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type chatGPTResponseBody struct {
	Choices []chatChoice `json:"choices"`
	Usage   chatUsage    `json:"usage"`
}

type chatGPTRequestBody struct {
	ReasoningEffort string           `json:"reasoning_effort,omitempty"`
	Model           string           `json:"model"`
	Messages        []chatMessage    `json:"messages"`
	Tools           []toolDefinition `json:"tools,omitempty"`
	ToolChoice      string           `json:"tool_choice,omitempty"`
}

type chatMessage struct {
	Role       string     `json:"role"`
	Content    any        `json:"content"`
	ToolCalls  []toolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

type toolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

type toolDefinition struct {
	Type     string             `json:"type"`
	Function functionDefinition `json:"function"`
}

type functionDefinition struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

type chatChoice struct {
	Message      chatMessage `json:"message"`
	FinishReason string      `json:"finish_reason"`
}

type chatUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

var client = &http.Client{Timeout: 5 * time.Minute}

func completions(ctx context.Context, messages []chatMessage, cfg chatConfig, tools []toolDefinition, final bool) (*chatGPTResponseBody, error) {
	request := chatGPTRequestBody{Model: cfg.Mode, ReasoningEffort: cfg.ReasoningEffort, Messages: messages, Tools: tools}
	if len(tools) > 0 {
		request.ToolChoice = "auto"
		if final {
			request.ToolChoice = "none"
		}
	}
	body, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	var result chatGPTResponseBody
	if err := apiJSON(ctx, cfg, http.MethodPost, "/chat/completions", body, &result); err != nil {
		return nil, err
	}
	if len(result.Choices) == 0 {
		return nil, fmt.Errorf("chat completions returned no choices")
	}
	return &result, nil
}

func apiJSON(ctx context.Context, cfg chatConfig, method, path string, body []byte, out any) error {
	base := strings.TrimRight(strings.TrimSpace(cfg.ProxyURL), "/")
	if base == "" {
		base = defaultBase
	}
	req, err := http.NewRequestWithContext(ctx, method, base+path, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("API 地址无效")
	}
	req.Header.Set("Accept", "application/json")
	if cfg.Apikey != "" {
		req.Header.Set("Authorization", "Bearer "+cfg.Apikey)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("%s 连接失败，请检查 API 地址和网络", path)
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return fmt.Errorf("%s HTTP %d，请检查 API Key 和权限", path, res.StatusCode)
	}
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s HTTP %d", path, res.StatusCode)
	}
	if strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		return fmt.Errorf("%s 返回了网页，请检查 API 地址和鉴权", path)
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(out); err != nil {
		return fmt.Errorf("%s 未返回有效的 JSON 数据", path)
	}
	return nil
}
func listModels(ctx context.Context, cfg chatConfig) ([]string, error) {
	var models struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := apiJSON(ctx, cfg, http.MethodGet, "/models", nil, &models); err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(models.Data))
	for _, m := range models.Data {
		if validModel(m.ID) {
			ids = append(ids, m.ID)
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("当前接口没有返回可用模型")
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}
