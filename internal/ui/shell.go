package ui

import (
	"errors"
	"github.com/egoist/mygo"
)

// openPath 用系统默认方式打开路径（访达/资源管理器）。
//
// 只在用户主动点击时调用，不做隐式打开。
func openPath(path string) error {
	if path == "" {
		return errors.New("path is empty")
	}
	return mygo.Shell.OpenPath(path)
}
