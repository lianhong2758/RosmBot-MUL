package chatgpt

import (
	"os/exec"
	"syscall"
)

func hideMCPWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
