package kanban

import (
	log "github.com/sirupsen/logrus"
	"golang.org/x/sys/windows"
	"os"
)

func init() {
	// 服务、管道和自动测试环境可能没有控制台，不应因此退出。
	stdin := windows.Handle(os.Stdin.Fd())
	var mode uint32
	if windows.GetConsoleMode(stdin, &mode) == nil {
		mode &^= windows.ENABLE_QUICK_EDIT_MODE | windows.ENABLE_MOUSE_INPUT | windows.ENABLE_INSERT_MODE | windows.ENABLE_WINDOW_INPUT | windows.ENABLE_VIRTUAL_TERMINAL_INPUT
		mode |= windows.ENABLE_EXTENDED_FLAGS | windows.ENABLE_PROCESSED_INPUT | windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT
		_ = windows.SetConsoleMode(stdin, mode)
	}
	stdout := windows.Handle(os.Stdout.Fd())
	if windows.GetConsoleMode(stdout, &mode) != nil {
		log.SetFormatter(&ColorNotFormatter{})
		return
	}
	mode |= windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING | windows.ENABLE_PROCESSED_OUTPUT
	if windows.SetConsoleMode(stdout, mode) != nil {
		log.SetFormatter(&ColorNotFormatter{})
	} else {
		log.SetFormatter(&ColorFormatter{})
	}
}
