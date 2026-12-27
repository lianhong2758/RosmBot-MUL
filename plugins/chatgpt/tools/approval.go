package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type bashArgs struct {
	Command    string `json:"command"`
	Background bool   `json:"run_in_background"`
	Timeout    int    `json:"timeout"`
}

func authorize(ctx context.Context, name, args string, ask func(context.Context, string) error) error {
	var detail string
	switch name {
	case "Bash":
		var in bashArgs
		if json.Unmarshal([]byte(args), &in) != nil || strings.TrimSpace(in.Command) == "" || in.Background || len(in.Command) > 1200 {
			return errors.New("仅允许执行不超过 1200 字节的 Bash 前台命令")
		}
		detail = fmt.Sprintf("Bash 将以机器人账户权限运行，能访问工作目录之外的文件。命令：%q", in.Command)
	case "SendMedia":
		in, err := parseMedia([]byte(args))
		if err != nil {
			return err
		}
		if in.Index > 0 {
			detail = fmt.Sprintf("将当前对话中的第 %d 张图片重发到当前会话，群内所有人可见", in.Index)
			break
		}
		detail = fmt.Sprintf("将 %q 作为%s发送到当前会话，群内所有人可见", in.Path, map[string]string{"image": "图片", "file": "文件"}[in.Kind])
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
			detail += fmt.Sprintf("（创建或覆盖，%d 字节）\n预览：%q", len(in.Content), Clip(in.Content, 500))
		} else {
			detail += fmt.Sprintf("（全部替换：%t）\n预览：%q → %q", in.All, Clip(in.Old, 250), Clip(in.New, 250))
		}
	case "Read", "Glob", "Grep", "WebFetch":
		return ctx.Err()
	default:
		return errors.New("工具尚未配置授权规则")
	}
	if ask == nil {
		return errors.New("缺少操作确认")
	}
	return ask(ctx, detail)
}
