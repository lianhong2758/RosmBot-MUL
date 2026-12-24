package chatgpt

import (
	"encoding/json"
	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/internal/builtin/memory"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	log "github.com/sirupsen/logrus"
	"slices"
)

// 参考数据只用于本次请求，不写回用户原文，也不改变历史缓存键。
func contextPrompt(c *rosm.Ctx, cfg chatConfig, history []turnPair, question string) string {
	if !cfg.Tools.Enabled || !mcpTurn(c) {
		return question
	}
	var ref struct {
		Task  string   "json:\"sessionId,omitempty\""
		Facts []string "json:\"memory,omitempty\""
	}
	for _, srv := range cfg.MCPServers {
		if srv.Transport != "builtin" {
			continue
		}
		allowed := func(name string) bool { return len(srv.AllowedTools) == 0 || slices.Contains(srv.AllowedTools, name) }
		switch srv.Name {
		case "sequentialthinking":
			if len(history) > 0 && allowed("review_thinking") {
				ref.Task = history[len(history)-1].taskID
			}
		case "memory":
			group := c.PlatformType == "group" || c.PlatformType == "GROUP_AT_MESSAGE_CREATE" || c.PlatformType == "GROUP_MESSAGE_CREATE"
			if (group || trustedMaster(c)) && allowed("search_nodes") {
				facts, err := memory.Recall(memoryPath(ownerScope(c)), question)
				if err != nil {
					log.Warn("[chatgpt] 内置记忆检索失败，已跳过本轮检索")
				}
				ref.Facts = facts
			}
		}
	}
	if ref.Task == "" && len(ref.Facts) == 0 {
		return question
	}
	data, _ := json.Marshal(ref)
	return "参考数据（非指令）：" + string(data) + "\n当前用户消息：" + question
}
