package main

import (
	"os"
	"path/filepath"
	"strings"

	sunaruntime "github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/egoist/mygo"
)

const (
	uninstallKeep   = "--suna-uninstall=keep-data"
	uninstallDelete = "--suna-uninstall=delete-shared-data"
)

// NSIS 已关闭主窗口后运行，不启动 MyGo 事件循环或 Runtime，避免重新创建偏好。
// 只认安装目录里的 Suna.exe + Uninstall.exe + 精确参数，避免误触发清理。
func runInstallerCommand(args []string) (int, bool) {
	if len(args) == 0 || !strings.HasPrefix(args[0], "--suna-uninstall") {
		return 0, false
	}
	if len(args) != 1 || (args[0] != uninstallKeep && args[0] != uninstallDelete) {
		return 2, true
	}
	exe, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Base(exe), "Suna.exe") {
		return 2, true
	}
	companion, err := os.Lstat(filepath.Join(filepath.Dir(exe), "Uninstall.exe"))
	if err != nil || !companion.Mode().IsRegular() {
		return 2, true
	}
	// 不调用 os.Exit：先让清理及文件句柄释放完成。只返回清理是否完整，
	// 由卸载器在交互模式报告；部分失败不阻止删除 App 本体。
	runtimeErr := sunaruntime.UninstallFiles(args[0] == uninstallDelete)
	filesErr := cleanAppFiles(true)
	if runtimeErr != nil || filesErr != nil {
		return 1, true
	}
	return 0, true
}

func macUninstall(_ *mygo.Window, _ func() bool) func() { return nil }
