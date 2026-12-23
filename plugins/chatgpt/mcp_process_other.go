//go:build !windows

package chatgpt

import "os/exec"

func hideMCPWindow(*exec.Cmd) {}
