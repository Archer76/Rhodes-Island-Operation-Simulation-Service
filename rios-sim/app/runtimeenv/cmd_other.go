//go:build !windows

package runtimeenv

import "os/exec"

// HideConsoleWindow 在非 Windows 平台上为空操作。
func HideConsoleWindow(_ *exec.Cmd) {}
