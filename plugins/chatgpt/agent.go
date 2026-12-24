package chatgpt

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type agentResult struct {
	Messages []chatMessage
	Reply    string
	TaskID   string
	Usage    chatUsage
}

func runAgent(ctx context.Context, caller *rosm.Ctx, messages []chatMessage, cfg chatConfig) (agentResult, error) {
	return runWithCatalog(ctx, caller, messages, cfg, buildToolCatalog(ctx, caller, cfg))
}

func runWithCatalog(ctx context.Context, caller *rosm.Ctx, messages []chatMessage, cfg chatConfig, catalog toolCatalog) (agentResult, error) {
	result := agentResult{Messages: messages}
	calls := 0
	for round := 0; round <= cfg.Tools.MaxRounds; round++ {
		final := round == cfg.Tools.MaxRounds || calls >= cfg.Tools.MaxCalls
		response, err := completions(ctx, result.Messages, cfg, catalog.Definitions, final)
		if err != nil {
			return result, err
		}
		result.Usage.PromptTokens += response.Usage.PromptTokens
		result.Usage.CompletionTokens += response.Usage.CompletionTokens
		result.Usage.TotalTokens += response.Usage.TotalTokens
		reply := response.Choices[0].Message
		if reply.Role != "assistant" {
			return result, fmt.Errorf("invalid assistant role %q", reply.Role)
		}
		if len(reply.ToolCalls) == 0 {
			if response.Choices[0].FinishReason == "length" {
				return result, fmt.Errorf("model response was truncated; retry with a shorter conversation")
			}
			text, ok := reply.Content.(string)
			if !ok || strings.TrimSpace(text) == "" {
				return result, fmt.Errorf("model returned no final text")
			}
			result.Reply = strings.TrimSpace(text)
			reply.Content = result.Reply
			result.Messages = append(result.Messages, reply)
			return result, nil
		}
		if final {
			return result, fmt.Errorf("tool call limit reached and model did not return final text")
		}
		seen := make(map[string]bool)
		for _, call := range reply.ToolCalls {
			if call.ID == "" || seen[call.ID] || call.Type != "function" {
				return result, fmt.Errorf("model returned malformed tool calls")
			}
			seen[call.ID] = true
		}
		result.Messages = append(result.Messages, reply)
		for _, call := range reply.ToolCalls {
			var output toolResult
			var callErr error
			route, found := catalog.Routes[call.Function.Name]
			if calls >= cfg.Tools.MaxCalls {
				callErr = fmt.Errorf("tool call limit reached")
			} else {
				calls++
				if !found {
					callErr = fmt.Errorf("unknown or unauthorized tool %q", call.Function.Name)
				} else {
					timeout, cancel := context.WithTimeout(ctx, cfg.callTimeout())
					output, callErr = executeTool(timeout, caller, route, call.Function.Arguments)
					cancel()
				}
			}
			if callErr != nil {
				data, _ := json.Marshal(map[string]any{"error": callErr.Error()})
				output = toolResult{Text: string(data)}
			}
			if output.TaskID != "" {
				result.TaskID = output.TaskID
			}
			if caller != nil && caller.Bot != nil {
				for _, image := range output.Images {
					caller.Send(message.ImageByte(image))
				}
			}
			result.Messages = append(result.Messages, chatMessage{Role: "tool", ToolCallID: call.ID, Content: output.Text})
		}
	}
	return result, fmt.Errorf("tool round limit reached")
}

func executeTool(ctx context.Context, caller *rosm.Ctx, route toolRoute, args string) (result toolResult, err error) {
	defer func() {
		if p := recover(); p != nil {
			result = toolResult{}
			err = fmt.Errorf("tool execution panicked: %v", p)
		}
	}()
	if err := ctx.Err(); err != nil {
		return toolResult{}, err
	}
	return route.Execute(ctx, caller, args)
}
