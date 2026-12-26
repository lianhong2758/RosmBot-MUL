package chatgpt

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/lianhong2758/RosmBot-MUL/message"
	"github.com/lianhong2758/RosmBot-MUL/rosm"
)

type task struct {
	cancel   context.CancelFunc
	token    string
	decision chan bool
}

var active = map[rosm.SessionKey]*task{}
var taskMu sync.Mutex

// 控制消息不等待会话锁，否则无法中断正在执行的请求。
func control(c *rosm.Ctx, q string) (string, bool) {
	cmd, token := split(q)
	if q != "stop" && cmd != "确认" && cmd != "拒绝" {
		return "", false
	}
	taskMu.Lock()
	defer taskMu.Unlock()
	t := active[c.SessionKey()]
	if q == "stop" {
		if t == nil {
			return "当前没有运行中的对话", true
		}
		t.cancel()
		t.token = ""
		return "已请求停止当前对话和工具，已完成的操作不会回滚", true
	}
	if !c.IsMaster() || t == nil || token == "" || t.token != token {
		return "没有匹配的确认请求", true
	}
	t.token = ""
	t.decision <- cmd == "确认"
	return "", true
}

const confirmationTimeout = 5 * time.Minute

type sessionContextKey struct{}
type approvalKey struct{}
type approval func(context.Context, string) error

func startTask(c *rosm.Ctx) (context.Context, func(), bool) {
	key := c.SessionKey()
	taskMu.Lock()
	defer taskMu.Unlock()
	if active[key] != nil {
		return nil, nil, false
	}
	ctx, cancel := context.WithCancel(c.Context())
	t := &task{cancel: cancel}
	active[key] = t
	ask := approval(func(ctx context.Context, detail string) error {
		if !c.IsMaster() {
			return errors.New("仅主人可执行敏感操作")
		}
		s, _ := ctx.Value(sessionContextKey{}).(*session)
		if s != nil && s.approved {
			return ctx.Err()
		}
		token := uuid.NewString()[:8]
		ch := make(chan bool, 1)
		taskMu.Lock()
		if ctx.Err() != nil {
			taskMu.Unlock()
			return ctx.Err()
		}
		t.token, t.decision = token, ch
		taskMu.Unlock()
		defer func() { taskMu.Lock(); t.token = ""; taskMu.Unlock() }()
		prompt := fmt.Sprintf("敏感操作待确认（5 分钟内，仅本会话主人）\n%s\n确认后，本对话后续所有敏感操作将自动同意，直至 //reset 或会话过期。\n回复 //确认 %s 或 //拒绝 %s", detail, token, token)
		if !c.SendMarkdownImage(prompt) && c.Send(message.Text(prompt))["code"] != "0" {
			return errors.New("确认消息发送失败，未执行")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(confirmationTimeout):
			return errors.New("确认超时，未执行")
		case yes := <-ch:
			if !yes || !c.IsMaster() {
				return errors.New("已拒绝操作，未执行")
			}
			if s != nil && ctx.Err() == nil {
				s.approved = true
			}
			return ctx.Err()
		}
	})
	return context.WithValue(ctx, approvalKey{}, ask), func() {
		taskMu.Lock()
		defer taskMu.Unlock()
		cancel()
		delete(active, key)
	}, true
}

type bashArgs struct {
	Command    string `json:"command"`
	Background bool   `json:"run_in_background"`
	Timeout    int    `json:"timeout"`
}

func authorize(ctx context.Context, name, args string) error {
	var detail string
	switch name {
	case "Bash":
		var in bashArgs
		if json.Unmarshal([]byte(args), &in) != nil || strings.TrimSpace(in.Command) == "" || in.Background || len(in.Command) > 1200 {
			return errors.New("仅允许执行不超过 1200 字节的 Bash 前台命令")
		}
		detail = fmt.Sprintf("Bash 将以机器人账户权限运行，能访问工作目录之外的文件。命令：%q", in.Command)
	case "Write", "Edit":
		var in struct {
			Path    string `json:"file_path"`
			Content string `json:"content"`
			Old     string `json:"old_string"`
			New     string `json:"new_string"`
			All     bool   `json:"replace_all"`
		}
		if json.Unmarshal([]byte(args), &in) != nil || in.Path == "" || len(in.Path) > 512 {
			return errors.New("文件路径无效")
		}
		detail = fmt.Sprintf("%s 文件 %q", name, in.Path)
		if name == "Write" {
			detail += fmt.Sprintf("（创建或覆盖，%d 字节）\n预览：%q", len(in.Content), clip(in.Content, 500))
		} else {
			detail += fmt.Sprintf("（全部替换：%t）\n预览：%q → %q", in.All, clip(in.Old, 250), clip(in.New, 250))
		}
	default:
		return ctx.Err()
	}
	ask, ok := ctx.Value(approvalKey{}).(approval)
	if !ok {
		return errors.New("缺少操作确认")
	}
	return ask(ctx, detail)
}
