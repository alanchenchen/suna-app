package runtime

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// shellPathTimeout 限制探测登录 shell 的总时间。
//
// 用户的 rc 文件可能加载插件、访问网络挂载；探测失败就退回常见目录，
// 不能让 daemon 启动被一个慢 shell 拖住。
const shellPathTimeout = 2 * time.Second

// probeShellPath 读取用户登录 shell 的真实 PATH，失败返回空。
//
// macOS 双击 .app 启动时进程 PATH 只有 /usr/bin:/bin:/usr/sbin:/sbin。
// 直接猜目录永远猜不全：Homebrew、nvm、pyenv、cargo、g、asdf 各写各的位置。
// 问一次用户自己的 shell 才是准确答案，与编辑器启动集成终端时的做法一致。
var probeShellPath = func() string {
	shell := strings.TrimSpace(os.Getenv("SHELL"))
	if shell == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), shellPathTimeout)
	defer cancel()
	// -ilc 同时覆盖交互配置（.zshrc/.bashrc）与登录配置（.zprofile/.bash_profile）。
	// 少数 shell 在无 TTY 时对 -i 报错，再用 -lc 试一次登录配置。
	for _, flags := range []string{"-ilc", "-lc"} {
		if ctx.Err() != nil {
			break
		}
		if path := runShellPath(ctx, shell, flags); path != "" {
			return path
		}
	}
	return ""
}

// runShellPath 用给定参数运行一次 shell，取出它打印的 PATH。
//
// 用 printenv 而不是 `printf "$PATH"`：fish 的 PATH 是列表，双引号展开会用空格
// 而不是冒号连接，解析会错。printenv 输出的是原样的环境变量值，与 shell 无关。
func runShellPath(ctx context.Context, shell, flags string) string {
	command := exec.CommandContext(ctx, shell, flags, `printenv PATH`)
	command.Dir = neutralDir()
	// 只取 stdout：rc 文件可能往 stderr 写提示。
	output, err := command.Output()
	if err != nil {
		return ""
	}
	return parseShellPathOutput(output)
}

// parseShellPathOutput 从 shell 输出里取出 PATH。
//
// rc 文件可能在 PATH 前后打印内容，所以取最后一行非空内容：printenv 的输出
// 就是 PATH 本身，前面多出来的行是 rc 文件的打印。
//
// 固定用 ":" 分割：这是 POSIX shell 的 PATH 格式，与运行平台无关。
func parseShellPathOutput(output []byte) string {
	lines := strings.Split(strings.ReplaceAll(string(output), "\r\n", "\n"), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return mergePath(":", line)
		}
	}
	return ""
}

// mergePath 按顺序合并多段 PATH，去重并保留首次出现的位置。
//
// sep 由调用方决定：shell 探测结果是 ":"，当前进程的 PATH 用平台分隔符。
// 空条目丢弃：rc 文件里 `PATH="$PATH:"` 这类写法会产生空段。
func mergePath(sep string, paths ...string) string {
	seen := make(map[string]bool, 32)
	out := make([]string, 0, 32)
	for _, path := range paths {
		for _, dir := range strings.Split(path, sep) {
			if dir == "" || seen[dir] {
				continue
			}
			seen[dir] = true
			out = append(out, dir)
		}
	}
	return strings.Join(out, sep)
}

// daemonPath 决定交给 daemon 的 PATH。
//
// 优先用登录 shell 的真实 PATH，与 App 自己的 PATH 合并：App 可能从终端启动、
// 带着 shell 里没有的目录，shell 的 PATH 也可能缺系统目录，两边都保留。
// 探测失败才补全常见目录。Windows 的 GUI 进程本来就继承用户 PATH，不做改动。
func daemonPath(current string) string {
	if isWindows() {
		return current
	}
	if probed := probeShellPath(); probed != "" {
		return mergePath(string(filepath.ListSeparator), probed, current)
	}
	return augmentPath(current)
}

// daemonPathCandidates 是探测失败时的兜底目录，测试可替换。
var daemonPathCandidates = func(home string) []string {
	paths := []string{"/opt/homebrew/bin", "/usr/local/bin"}
	if home != "" {
		paths = append(paths,
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "go", "bin"),
		)
	}
	return paths
}

// augmentPath 把真实存在的常见目录补到 PATH 前面。
//
// 只加入存在的目录，且不覆盖已有条目：用户自己配的顺序优先。
func augmentPath(current string) string {
	home, _ := userHomeDir()
	candidates := daemonPathCandidates(home)

	present := make(map[string]bool, len(candidates)+4)
	for _, dir := range filepath.SplitList(current) {
		present[dir] = true
	}
	var missing []string
	for _, dir := range candidates {
		if present[dir] || !isDirectory(dir) {
			continue
		}
		present[dir] = true
		missing = append(missing, dir)
	}
	if len(missing) == 0 {
		return current
	}
	// 补在前面：这些目录里的工具应当优先于 /usr/bin 里的同名旧版本。
	sep := string(filepath.ListSeparator)
	return mergePath(sep, strings.Join(missing, sep), current)
}

// isDirectory 报告路径是否为目录。
func isDirectory(path string) bool {
	info, err := osStat(path)
	return err == nil && info.IsDir()
}
