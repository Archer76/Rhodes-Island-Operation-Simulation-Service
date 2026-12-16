//go:build windows

package runtimeenv

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

// HideConsoleWindow 在 Windows 下为后台管道子进程附加 CREATE_NO_WINDOW，
// 防止 GUI 进程拉起 python / rios-sim 时闪烁空白 cmd 窗口。
func HideConsoleWindow(cmd *exec.Cmd) {
	if cmd == nil {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
