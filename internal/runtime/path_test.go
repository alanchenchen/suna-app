package runtime

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// skipOnWindows 跳过只在 POSIX 上有意义的用例。
//
// daemonPath 在 Windows 上是 no-op：GUI 进程本来就继承用户 PATH，
// 不需要探测登录 shell。
func skipOnWindows(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("daemonPath is a no-op on Windows")
	}
}

// GUI 启动的 App 只有系统 PATH，daemon 继承后 MCP 的 npx 就找不到了。
// 补全只加入真实存在的目录，且不覆盖用户已有的顺序。
func TestDaemonPathAddsMissingDirs(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	got := daemonPath("/usr/bin:/bin")
	if !strings.HasPrefix(got, brew) {
		t.Fatalf("daemonPath = %q, want %q first", got, brew)
	}
	if !strings.HasSuffix(got, "/usr/bin:/bin") {
		t.Fatalf("daemonPath dropped the original PATH: %q", got)
	}
}

// 已经存在的目录不重复加入，顺序也不变。
func TestDaemonPathKeepsExistingOrder(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	current := brew + ":/usr/bin"
	if got := daemonPath(current); got != current {
		t.Fatalf("daemonPath reordered an already complete PATH: %q", got)
	}
}

// 不存在的目录不加入：避免把空目录塞进 PATH。
func TestDaemonPathSkipsMissingDirs(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	existing := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(existing, 0o755); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(t.TempDir(), "nope", "bin")
	restore := stubDaemonPathList(t, home, []string{existing, missing})
	defer restore()

	got := daemonPath("/usr/bin")
	if !strings.Contains(got, existing) {
		t.Fatalf("daemonPath skipped an existing directory: %q", got)
	}
	if strings.Contains(got, missing) {
		t.Fatalf("daemonPath added a missing directory: %q", got)
	}
}

// 空 PATH 也要得到补全结果，而不是只剩分隔符。
func TestDaemonPathFromEmpty(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	if got := daemonPath(""); got != brew {
		t.Fatalf("daemonPath(\"\") = %q, want %q", got, brew)
	}
}

// withDaemonPath 只替换 PATH 条目，其余环境变量原样保留。
func TestWithDaemonPathReplacesOnlyPath(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	got := withDaemonPath([]string{"HOME=/tmp", "PATH=/usr/bin", "LANG=en"})
	joined := strings.Join(got, "\n")
	if strings.Count(joined, "PATH=") != 1 {
		t.Fatalf("PATH duplicated: %q", got)
	}
	for _, want := range []string{"HOME=/tmp", "LANG=en"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("withDaemonPath dropped %q: %q", want, got)
		}
	}
	if !strings.Contains(joined, "PATH="+brew) {
		t.Fatalf("withDaemonPath did not complete PATH: %q", got)
	}
}

// 没有 PATH 条目时补一条，而不是丢弃其余变量。
func TestWithDaemonPathAddsPath(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	got := withDaemonPath([]string{"HOME=/tmp"})
	if !strings.Contains(strings.Join(got, "\n"), "PATH="+brew) {
		t.Fatalf("withDaemonPath did not add PATH: %q", got)
	}
}

// 探测成功时以 shell 的 PATH 为主，同时保留 App 自己的目录。
func TestDaemonPathPrefersProbedShellPath(t *testing.T) {
	skipOnWindows(t)
	oldProbe := probeShellPath
	probeShellPath = func() string { return "/custom/bin:/usr/bin" }
	defer func() { probeShellPath = oldProbe }()

	// shell 的目录在前，App 独有的目录跟在后面，重复项只留一次。
	if got := daemonPath("/usr/bin:/bin"); got != "/custom/bin:/usr/bin:/bin" {
		t.Fatalf("daemonPath = %q, want the probed PATH first", got)
	}
}

// shell 输出里前面可能有 rc 文件的打印，只取最后一行非空内容。
func TestParseShellPathOutput(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output string
		want   string
	}{
		{"plain", "/opt/homebrew/bin:/usr/bin\n", "/opt/homebrew/bin:/usr/bin"},
		{"noise before", "welcome!\n/opt/homebrew/bin:/usr/bin\n", "/opt/homebrew/bin:/usr/bin"},
		{"trailing blank lines", "/a:/b\n\n\n", "/a:/b"},
		{"crlf", "/a:/b\r\n", "/a:/b"},
		{"duplicates collapsed", "/a:/b:/a\n", "/a:/b"},
		{"empty entries dropped", ":/a::/b:\n", "/a:/b"},
		{"empty output", "", ""},
		{"only whitespace", "\n\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := parseShellPathOutput([]byte(tc.output)); got != tc.want {
				t.Fatalf("parseShellPathOutput(%q) = %q, want %q", tc.output, got, tc.want)
			}
		})
	}
}

// 探测失败时退回补全常见目录，不能返回空 PATH。
func TestDaemonPathFallsBackWhenProbeFails(t *testing.T) {
	skipOnWindows(t)
	home := t.TempDir()
	brew := filepath.Join(t.TempDir(), "brew", "bin")
	if err := os.MkdirAll(brew, 0o755); err != nil {
		t.Fatal(err)
	}
	restore := stubDaemonPath(t, home, brew)
	defer restore()

	got := daemonPath("/usr/bin")
	if !strings.Contains(got, brew) || !strings.Contains(got, "/usr/bin") {
		t.Fatalf("fallback lost directories: %q", got)
	}
}

// stubDaemonPath 让 daemonPath 只看到测试目录：把 brew 目录当作唯一候选。
func stubDaemonPath(t *testing.T, home, brew string) func() {
	t.Helper()
	return stubDaemonPathList(t, home, []string{brew})
}

// stubDaemonPathList 用给定候选列表替换真实目录探测，并关掉 shell 探测。
func stubDaemonPathList(t *testing.T, home string, candidates []string) func() {
	t.Helper()
	oldHome, oldStat, oldCandidates, oldProbe := userHomeDir, osStat, daemonPathCandidates, probeShellPath
	userHomeDir = func() (string, error) { return home, nil }
	daemonPathCandidates = func(string) []string { return candidates }
	probeShellPath = func() string { return "" }
	osStat = func(path string) (os.FileInfo, error) {
		for _, candidate := range candidates {
			if path == candidate {
				// 候选目录是否真实存在由测试自己建；这里只模拟「存在」。
				if _, err := os.Stat(candidate); err == nil {
					return os.Stat("/")
				}
				return nil, os.ErrNotExist
			}
		}
		return nil, os.ErrNotExist
	}
	return func() {
		userHomeDir, osStat, daemonPathCandidates, probeShellPath = oldHome, oldStat, oldCandidates, oldProbe
	}
}
