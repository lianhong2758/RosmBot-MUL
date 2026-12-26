//go:build unix

package chatgpt

import (
	"os/exec"
	"sync"
	"syscall"
)

func bashPath() string { return "bash" }
func startShell(cmd *exec.Cmd) (func(), error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return sync.OnceFunc(func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }), nil
}
