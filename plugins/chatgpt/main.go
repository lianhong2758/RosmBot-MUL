package chatgpt

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"

	"github.com/lianhong2758/RosmBot-MUL/plugins/chatgpt/tools"
)

const plugin = "chatgpt"

type config struct {
	Apikey, ProxyURL, Mode, DefaultEffort string
	ContextBytes                          int
	// 保留旧配置，修改密钥时不丢失原有字段。
	Tools, MCPServers json.RawMessage `json:",omitempty"`
	ReasoningEffort   string          `json:",omitempty"`
}

var cfg = config{ProxyURL: "https://aeroaxiom.space/v1", Mode: "gpt-6-luna", DefaultEffort: "low", ContextBytes: 96000}
var settingsMu sync.Mutex

type room struct {
	Model  string `json:"model"`
	Effort string `json:"reasoning_effort"`
	Preset string `json:"preset"`
	ID     string `json:"preset_id"`
}
type preset struct{ ID, Content string }
type catalog map[string]preset

func read(key string, v any) error {
	data, err := rosm.PluginDB.FindString(plugin, key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal([]byte(data), v)
}
func save(key string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return rosm.PluginDB.InsertString(plugin, key, string(b))
}
func roomKey(c *rosm.Ctx) string {
	b, _ := json.Marshal(c.RoomKey())
	return "room:" + string(b)
}
func snapshot(c *rosm.Ctx) (config, string, error) {
	settingsMu.Lock()
	defer settingsMu.Unlock()
	var r room
	if err := read(roomKey(c), &r); err != nil {
		return cfg, "", err
	}
	out := cfg
	if r.Model != "" {
		out.Mode = r.Model
	}
	if r.Effort != "" {
		out.DefaultEffort = r.Effort
	}
	if out.ContextBytes < 4096 {
		out.ContextBytes = 96000
	}
	var presets catalog
	if r.Preset != "" {
		if err := read("presets", &presets); err != nil {
			return out, "", err
		}
		if p, ok := presets[r.Preset]; ok && p.ID == r.ID {
			return out, p.Content, nil
		}
	}
	return out, "", nil
}
func split(s string) (string, string) {
	s = strings.TrimSpace(s)
	if i := strings.IndexFunc(s, unicode.IsSpace); i >= 0 {
		return s[:i], strings.TrimSpace(s[i:])
	}
	return s, ""
}
func effort(s string) string {
	switch strings.ToLower(s) {
	case "l", "low", "低":
		return "low"
	case "m", "medium", "中":
		return "medium"
	case "h", "high", "高":
		return "high"
	case "x", "xh", "xhigh", "极高":
		return "xhigh"
	case "min", "minimal", "最低":
		return "minimal"
	case "n", "none", "关闭":
		return "none"
	}
	return ""
}
func manage(c *rosm.Ctx, cmd, args string) string {
	if cmd == "获取模型列表" {
		settingsMu.Lock()
		conf := cfg
		settingsMu.Unlock()
		ctx, cancel := context.WithTimeout(c.Context(), 30*time.Second)
		defer cancel()
		var res struct{ Data []struct{ ID string } }
		if err := request(ctx, conf, "/models", nil, &res); err != nil {
			return err.Error()
		}
		var ids []string
		for _, m := range res.Data {
			if m.ID != "" {
				ids = append(ids, m.ID)
			}
		}
		if len(ids) == 0 {
			return "接口未返回可用模型，保留原列表"
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		if save("models", ids) != nil {
			return "保存模型列表失败"
		}
		return fmt.Sprintf("已更新 %d 个模型，发送「查看模型列表」查看", len(ids))
	}
	settingsMu.Lock()
	defer settingsMu.Unlock()
	key := roomKey(c)
	var r room
	presets := catalog{}
	if read(key, &r) != nil || read("presets", &presets) != nil {
		return "读取设置失败"
	}
	name, rest := split(args)
	const failed = "保存设置失败"
	switch cmd {
	case "查看模型列表":
		var ids []string
		if read("models", &ids) != nil {
			return "读取模型列表失败"
		}
		if len(ids) == 0 {
			ids = []string{"请先发送「获取模型列表」"}
		}
		if r.Model == "" {
			r.Model = cfg.Mode
		}
		if r.Effort == "" {
			r.Effort = cfg.DefaultEffort
		}
		return "本房间：" + r.Model + " (" + r.Effort + ")\n" + strings.Join(ids, "\n")
	case "设置模型":
		level := effort(rest)
		if rest == "" {
			level = cfg.DefaultEffort
		}
		if name == "" || level == "" {
			return "用法：设置模型 <模型名> [n/min/l/m/h/xh]"
		}
		r.Model, r.Effort = name, level
		if save(key, r) != nil {
			return failed
		}
		return "本房间模型已设置为 " + name + " (" + level + ")"
	case "添加预设":
		if name == "" || name == "列表" {
			return "用法：添加预设 <名称> [预设内容]"
		}
		p := presets[name]
		if p.ID == "" {
			p.ID = uuid.NewString()
		}
		p.Content = rest
		presets[name] = p
		if save("presets", presets) != nil {
			return failed
		}
		return "已保存预设 " + name
	case "删除预设":
		if _, ok := presets[args]; !ok {
			return "请指定已有的预设名称"
		}
		delete(presets, args)
		if save("presets", presets) != nil {
			return failed
		}
		return "已删除预设 " + args
	case "设置预设":
		p, ok := presets[args]
		if !ok {
			return "预设不存在"
		}
		r.Preset, r.ID = args, p.ID
	case "删除本群预设":
		r.Preset, r.ID = "", ""
	case "查看预设":
		if args != "" && args != "列表" {
			p, ok := presets[args]
			if !ok {
				return "预设不存在"
			}
			return args + "\n" + p.Content
		}
		var names []string
		for k := range presets {
			names = append(names, k)
		}
		slices.Sort(names)
		current := "无"
		if p, ok := presets[r.Preset]; ok && p.ID == r.ID {
			current = r.Preset
		}
		return "本房间预设：" + current + "\n预设列表：" + strings.Join(names, "、")
	default:
		return "未知命令"
	}
	if save(key, r) != nil {
		return failed
	}
	if r.Preset == "" {
		return "已解除本房间预设"
	}
	return "本房间预设已设置为 " + r.Preset
}

func init() {
	en := rosm.Register(rosm.Plugin{Name: plugin, Description: "ChatGPT 连续对话与主人工具", DataFolder: plugin, SettingsDB: "chatgpt.db", Config: &cfg})
	var stop func()
	en.OnStart(func() error {
		var err error
		toolkit, err = tools.New(filepath.Join(en.Folder(), "workspace"))
		if err != nil {
			return err
		}
		stop = startCleanup()
		return nil
	})
	en.OnClose(func() error {
		if stop != nil {
			stop()
		}
		if toolkit != nil {
			return toolkit.Close()
		}
		return nil
	})
	en.OnRex(`^//([\s\S]*)$`).
		Usage("//<内容>").Description("连续对话").
		Usage("//图片 [问题]", "//文件 [问题]").Description("等待本人上传附件").
		Usage("//reset").Description("重置个人对话").
		Usage("//stop").Description("停止当前对话及工具").
		UsageFor(rosm.Master, "//确认 <验证码>", "//拒绝 <验证码>").
		Handle(func(c *rosm.Ctx) {
			q := question(c)
			reply, usage := chat(c, q)
			if reply == "" {
				return
			}

			if q == "reset" {
				c.Send(message.Text(reply))
				return
			}
			// 统计只用于绘图，文本回退保留原始回答。
			md := reply
			if usage != nil {
				if usage.missing {
					md += "\n\n---\n\n本次 Token 用量未完整返回"
				} else {
					md += fmt.Sprintf("\n\n---\n\n本次消耗Token：%d + %d = %d", usage.Input, usage.Output, usage.Input+usage.Output)
				}
			}
			if !c.SendMarkdownImage(md) {
				c.Send(message.Text(reply))
			}
		})

	en.OnRex(`(?i)^/?设置\s*openai\s*apikey\s*(.*)$`).Require(rosm.Master).NoAt().Usage("设置 OpenAI apikey <密钥>").Handle(func(c *rosm.Ctx) {
		key := strings.TrimSpace(c.Arg(1))
		if key == "" || strings.ContainsAny(key, " \t\r\n") {
			c.Send(message.Text("请提供有效密钥，建议私聊设置"))
			return
		}
		settingsMu.Lock()
		old := cfg.Apikey
		cfg.Apikey = key
		err := en.SaveConfig()
		if err != nil {
			cfg.Apikey = old
		}
		settingsMu.Unlock()
		if err != nil {
			c.Send(message.Text("密钥保存失败"))
			return
		}
		c.Send(message.Text("已更新全局 OpenAI 密钥"))
	})
	en.OnCommand("获取模型列表").Require(rosm.Master).NoAt().
		Description("从接口更新模型缓存").
		Handle(managementHandler("获取模型列表"))

	en.OnCommand("查看模型列表").Require(rosm.Master).NoAt().
		Description("查看缓存列表和本房间模型").
		Handle(managementHandler("查看模型列表"))

	en.OnCommand("设置模型").Require(rosm.Master).NoAt().
		Usage("<模型名> [思考等级]").Description("设置本房间模型和思考等级").
		Handle(managementHandler("设置模型"))

	en.OnCommand("添加预设").Require(rosm.Master).NoAt().
		Usage("<名称> [预设内容]").Description("创建或覆盖共享预设").
		Handle(managementHandler("添加预设"))

	en.OnCommand("删除预设").Require(rosm.Master).NoAt().
		Usage("<名称>").Description("删除共享预设").
		Handle(managementHandler("删除预设"))

	en.OnCommand("设置预设").Require(rosm.Master).NoAt().
		Usage("<名称>").Description("选择本房间预设").
		Handle(managementHandler("设置预设"))

	en.OnCommand("删除本群预设").Require(rosm.Master).NoAt().
		Description("解除本房间预设绑定").
		Handle(managementHandler("删除本群预设"))

	// 兼容“查看预设列表”和“查看预设 名称”。
	en.OnRex(`^/?查看预设([\s\S]*)$`).Require(rosm.Master).NoAt().
		Usage("查看预设 <名称或列表>").Suggest("查看预设").
		Handle(func(c *rosm.Ctx) {
			c.Send(message.Text(manage(c, "查看预设", strings.TrimSpace(c.Arg(1)))))
		})
}

func managementHandler(name string) func(*rosm.Ctx) {
	return func(c *rosm.Ctx) {
		args := strings.TrimSpace(strings.TrimPrefix(c.Text, c.Keyword))
		c.Send(message.Text(manage(c, name, args)))
	}
}
