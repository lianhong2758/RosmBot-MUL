package tools

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"
)

// tRPC 原生 Bash 支持脱离上下文的后台任务，这里沿用工具声明并托管进程树。
type cappedOutput struct{ strings.Builder }

func (b *cappedOutput) Write(p []byte) (int, error) {
	if left := 16000 - b.Len(); left > 0 {
		b.Builder.Write(p[:min(left, len(p))])
	}
	return len(p), nil
}

const bashTimeout = 120 * time.Second

func bash(ctx context.Context, workspace, args string) string {
	var in bashArgs
	if json.Unmarshal([]byte(args), &in) != nil || in.Background || ctx.Err() != nil {
		return "命令未执行"
	}
	if in.Timeout > 0 && int64(in.Timeout) < bashTimeout.Milliseconds() {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(in.Timeout)*time.Millisecond)
		defer cancel()
	}
	cmd := exec.Command(bashPath(), "--noprofile", "--norc", "-s")
	cmd.Dir = workspace
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "BASH_ENV=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	var output cappedOutput
	cmd.Stdout = &output
	cmd.Stderr = &output
	cmd.WaitDelay = time.Second
	input, err := cmd.StdinPipe()
	if err != nil {
		return "无法创建 Bash 输入管道"
	}
	defer input.Close()
	// 先纳入进程组，再交付已确认的脚本。
	kill, err := startShell(cmd)
	if err != nil {
		return "无法启动受控 Bash，请检查 Bash 安装和进程权限"
	}
	defer kill()
	stop := context.AfterFunc(ctx, kill)
	defer stop()
	if ctx.Err() == nil {
		_, err = input.Write([]byte(in.Command + "\n"))
	}
	input.Close()
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return "命令已取消或超时"
	}
	if err != nil {
		return "命令输入失败"
	}
	if waitErr != nil {
		return waitErr.Error() + "\n" + output.String()
	}
	return "exit 0\n" + output.String()
}
