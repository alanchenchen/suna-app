//go:build !windows

package runtime

import "syscall"

// hiddenProcAttr 只在 Windows 需要隐藏新建的控制台窗口。
func hiddenProcAttr() *syscall.SysProcAttr { return nil }
