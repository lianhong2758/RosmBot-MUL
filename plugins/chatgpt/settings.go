package chatgpt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
	"github.com/lianhong2758/RosmBot-MUL/tool"
)

type roomSettings struct {
	Preset string `json:"preset,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"reasoning_effort,omitempty"`
}

var settingsMu sync.Mutex

func settingsKey(ctx *rosm.Ctx) string {
	b, _ := json.Marshal(ctx.RoomKey())
	return "room:" + string(b)
}

func loadSettings(ctx *rosm.Ctx) (roomSettings, error) {
	var s roomSettings
	raw, err := rosm.PluginDB.FindString("chatgpt", settingsKey(ctx))
	if errors.Is(err, sql.ErrNoRows) {
		// 兼容旧房间键下保存的纯文本预设名。
		s.Preset, err = rosm.PluginDB.FindString("chatgpt", tool.EncodeRoomKey(ctx.GroupID, ctx.GuildID))
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return s, err
	}
	if err != nil {
		return s, err
	}
	err = json.Unmarshal([]byte(raw), &s)
	return s, err
}

func updateSettings(ctx *rosm.Ctx, change func(*roomSettings)) error {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	s, err := loadSettings(ctx)
	if err != nil {
		return err
	}
	change(&s)
	raw, err := json.Marshal(s)
	if err != nil {
		return err
	}
	return rosm.PluginDB.InsertString("chatgpt", settingsKey(ctx), string(raw))
}

func (s roomSettings) apply(cfg chatConfig) chatConfig {
	if s.Model != "" {
		cfg.Mode = s.Model
	}
	if s.Effort != "" {
		cfg.ReasoningEffort = s.Effort
	}
	return cfg
}

func validModel(id string) bool {
	return id != "" && len(id) <= 256 && strings.IndexFunc(id, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) < 0
}

func effortName(e string) string {
	if e == "" {
		return configSnapshot().ReasoningEffort
	}
	return e
}

func setModel(ctx *rosm.Ctx) {
	id, level := ctx.Arg(1), strings.ToLower(ctx.Arg(2))
	if len(ctx.Match) > 3 || !validModel(id) {
		ctx.Send(message.Text("用法：设置模型 模型名 思考等级"))
		return
	}
	switch level {
	case "默认", "auto", "default", "":
		level = "minimal"
	case "关闭", "无":
		level = "none"
	case "最低", "mini":
		level = "minimal"
	case "低", "l":
		level = "low"
	case "中", "m":
		level = "medium"
	case "高", "h":
		level = "high"
	case "极高", "超高", "xh":
		level = "xhigh"
	case "none", "minimal", "low", "medium", "high", "xhigh":
	default:
		ctx.Send(message.Text("思考等级可选：默认、关闭、最低、低、中、高、极高"))
		return
	}
	if err := updateSettings(ctx, func(s *roomSettings) { s.Model = id; s.Effort = level }); err != nil {
		ctx.Send(message.Text("保存模型设置失败：", err))
		return
	}
	ctx.Send(message.Text("当前房间模型：", id, "\n思考等级：", effortName(level)))
}

func showModels(ctx *rosm.Ctx) {
	if len(ctx.Match) > 1 {
		ctx.Send(message.Text("用法：获取模型列表"))
		return
	}
	s, err := loadSettings(ctx)
	if err != nil {
		ctx.Send(message.Text("读取模型设置失败：", err))
		return
	}
	cfg := s.apply(configSnapshot())
	request, cancel := context.WithTimeout(ctx.Context(), 20*time.Second)
	defer cancel()
	ids, err := listModels(request, cfg)
	header := fmt.Sprintf("当前模型：%s\n思考等级：%s\n", cfg.Mode, effortName(cfg.ReasoningEffort))
	if err != nil {
		ctx.Send(message.Text(header, "获取模型列表失败：", err))
		return
	}
	var b strings.Builder
	b.WriteString(header)
	fmt.Fprintf(&b, "可用模型（%d）", len(ids))
	for _, id := range ids {
		if b.Len()+len(id) > 1800 {
			if ctx.Send(message.Text(b.String()))["code"] != "0" {
				return
			}
			b.Reset()
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(id)
	}
	ctx.Send(message.Text(b.String()))
}
