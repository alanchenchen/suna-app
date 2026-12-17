// Package runtime 负责发现或启动本机已安装的 Suna Runtime daemon，
// 并维护一条到它的公开 TCP NDJSON 连接。
//
// 边界：本包只做进程发现、启动、连接与 JSON-RPC framing；Session、Agent、
// Guard 的业务语义全部来自 protocol payload，本包不解释它们。
package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrorKind 是 Runtime 不可用原因的稳定分类，供 UI 决定恢复动作。
type ErrorKind string

const (
	// ErrNotInstalled 表示本机找不到 Runtime，需要引导安装。
	ErrNotInstalled ErrorKind = "not_installed"
	// ErrUnavailable 表示找到了 Runtime 但无法启动或连接。
	ErrUnavailable ErrorKind = "unavailable"
	// ErrIncompatible 表示 Runtime 存在但 protocol 不兼容。
	ErrIncompatible ErrorKind = "incompatible"
)

// Error 是 Runtime 层的可分类错误。
type Error struct {
	Kind ErrorKind
	Err  error
}

func (e *Error) Error() string {
	if e == nil || e.Err == nil {
		return ""
	}
	return e.Err.Error()
}

func (e *Error) Unwrap() error { return e.Err }

func (e *Error) Is(target error) bool {
	var t *Error
	if !errors.As(target, &t) {
		return false
	}
	return e.Kind == t.Kind
}

// ServeResult 是 `suna serve --json` 的 stdout。
type ServeResult struct {
	Status      string `json:"status"`
	PID         int    `json:"pid"`
	TCPEndpoint string `json:"tcp_endpoint"`
}

// managedBinaryPath 是 App 托管安装的 Runtime 固定路径。
//
// 直接放在数据目录根下（~/.suna/suna），不另建 bin/ 子目录：
//   - bin/ 是 PATH 目录的惯例，而这里不是 PATH，多一层没有意义；
//   - 用户视角只有一个 ~/.suna，里面就是 suna 自己的一切；
//   - 这一路径仅用于发现；卸载须另有 App 安装收据。
//
// 与 Runtime 自己管理的文件（config.toml、memory.db、logs/ 等）不冲突：
// Runtime 的 EnsureDataDirs 只创建已知子目录，不会覆盖未知文件。
func managedBinaryPath() string {
	home, err := userHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return ""
	}
	name := "suna"
	if isWindows() {
		name = "suna.exe"
	}
	return filepath.Join(home, ".suna", name)
}

// wellKnownPaths 是 GUI 启动时需要额外探测的安装位置。
//
// macOS 双击 .app 启动时进程 PATH 极简，只有 /usr/bin:/bin:/usr/sbin:/sbin，
// exec.LookPath 看不到 go install 与 Homebrew 的目录，必须显式探测。
var wellKnownPaths = func() []string {
	home, _ := userHomeDir()
	paths := make([]string, 0, 6)
	if home != "" {
		paths = append(paths,
			filepath.Join(home, "go", "bin", "suna"),
			filepath.Join(home, ".local", "bin", "suna"),
		)
	}
	paths = append(paths,
		"/opt/homebrew/bin/suna",
		"/usr/local/bin/suna",
	)
	return paths
}

// Discover 按优先级定位 Runtime 可执行文件，返回空字符串表示未安装。
//
// 顺序：PATH（shell 启动）→ 常见安装位置（GUI 启动的 PATH 补偿）→ App 托管目录。
// 用户手动安装的优先于 App 托管的，避免 App 覆盖用户既有环境。
func Discover() string {
	if path, err := lookPath("suna"); err == nil {
		return path
	}
	for _, candidate := range wellKnownPaths() {
		if isExecutable(candidate) {
			return candidate
		}
	}
	if managed := managedBinaryPath(); managed != "" && isExecutable(managed) {
		return managed
	}
	return ""
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// Launch 执行 `suna serve --json` 并解析返回的权威 endpoint。
//
// 不硬编码端口：daemon 在默认端口冲突时会回退到随机 loopback 端口，
// 返回的 tcp_endpoint 才是唯一可信地址。
func Launch(ctx context.Context, binary string) (ServeResult, error) {
	command := exec.CommandContext(ctx, binary, "serve", "--json")
	// 从用户主目录启动，避免 daemon 继承 App 的工作目录作为默认 workspace。
	command.Dir = neutralDir()
	// 隐藏 Windows 为控制台子进程新建的终端窗口：App 本身没有控制台，
	// 不传这个标志时窗口会一直存在，关掉它还会带停 daemon。
	command.SysProcAttr = hiddenProcAttr()
	// 清除 SUNA_RUN_DAEMON：它只用于 Runtime 自己的子进程，泄漏会让
	// `suna serve` 在前台运行且不输出 JSON。
	// 同时补全 GUI 启动时缺失的 PATH：daemon 用它启动 MCP 与 exec 工具。
	command.Env = withDaemonPath(withoutDaemonMode(os.Environ()))

	output, err := readServeOutput(ctx, command)
	if err != nil {
		return ServeResult{}, &Error{Kind: ErrUnavailable, Err: fmt.Errorf("runtime is unavailable: %w", err)}
	}
	return parseServeResult(output)
}

func parseServeResult(output []byte) (ServeResult, error) {
	var result ServeResult
	if err := decodeJSON(output, &result); err != nil {
		return ServeResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned an invalid startup response")}
	}
	if result.Status != "ready" || strings.TrimSpace(result.TCPEndpoint) == "" {
		return ServeResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned an unsupported startup response")}
	}
	if !isLoopbackEndpoint(result.TCPEndpoint) {
		return ServeResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned a non-loopback endpoint")}
	}
	return result, nil
}

func neutralDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		return home
	}
	return "."
}

func withoutDaemonMode(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		if strings.HasPrefix(entry, "SUNA_RUN_DAEMON=") {
			continue
		}
		out = append(out, entry)
	}
	return out
}

// withDaemonPath 把补全后的 PATH 写回环境变量列表，其余条目原样保留。
func withDaemonPath(env []string) []string {
	current := ""
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, "PATH="); ok {
			current = value
			break
		}
	}
	complete := daemonPath(current)
	out := make([]string, 0, len(env)+1)
	replaced := false
	for _, entry := range env {
		if strings.HasPrefix(entry, "PATH=") {
			if !replaced {
				out = append(out, "PATH="+complete)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, "PATH="+complete)
	}
	return out
}
