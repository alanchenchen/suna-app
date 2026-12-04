//go:build windows

package runtime

import "testing"

// Windows 上 daemonPath 必须是 no-op：GUI 进程本来就继承用户 PATH。
func TestDaemonPathNoopOnWindows(t *testing.T) {
	for _, current := range []string{"", `C:\Windows\System32`, `C:\a;C:\b`} {
		if got := daemonPath(current); got != current {
			t.Fatalf("daemonPath(%q) = %q, want unchanged", current, got)
		}
	}
}

// Windows 的 PATH 分隔符是分号，合并时不能按冒号切。
func TestMergePathUsesGivenSeparator(t *testing.T) {
	if got := mergePath(";", `C:\a;C:\b`, `C:\b;C:\c`); got != `C:\a;C:\b;C:\c` {
		t.Fatalf("mergePath = %q", got)
	}
}
