//go:build windows

package runtime

import "syscall"

// createNoWindow 让子进程拥有独立且不可见的控制台。
//
// App 是 windowsgui 构建，本身没有控制台；启动控制台子系统程序（suna.exe）
// 时若不带这个标志，Windows 会新建一个可见控制台窗口，关掉它还会向控制台里
// 的进程发送 CTRL_CLOSE_EVENT。
const createNoWindow = 0x08000000

func hiddenProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: createNoWindow, HideWindow: true}
}
