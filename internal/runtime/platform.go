package runtime

import "runtime"

// isWindows 报告当前平台是否为 Windows。
// 单独成文件，避免 discover.go 直接依赖 runtime 包的字符串比较。
func isWindows() bool { return runtime.GOOS == "windows" }
