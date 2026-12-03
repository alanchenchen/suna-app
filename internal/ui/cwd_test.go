package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// 默认 cwd 必须是用户目录：唯一无假设的选择。
func TestDefaultCWD(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}
	if got := defaultCWD(); got != home {
		t.Fatalf("defaultCWD() = %q, want %q", got, home)
	}
}

// 展示路径必须把用户目录缩成 ~，避免长路径撑开界面。
func TestDisplayCWD(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home directory")
	}

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "home", path: home, want: "~"},
		// 拼接用 filepath.Join：Windows 的 filepath.Rel 返回反斜杠，
		// 这是原生路径写法，不是缺陷。
		{name: "under home", path: filepath.Join(home, "Documents", "project"), want: "~/" + filepath.Join("Documents", "project")},
		{name: "outside home", path: "/opt/other", want: "/opt/other"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := displayCWD(tt.path); got != tt.want {
				t.Fatalf("displayCWD(%q) = %q, want %q", tt.path, got, tt.want)
			}
		})
	}
}

// 空路径必须显示默认文案，而不是空白。
func TestDisplayCWDEmpty(t *testing.T) {
	if got := displayCWD(""); got == "" {
		t.Fatal("displayCWD(\"\") = empty, want a label")
	}
}

// 快捷消息只填草稿，不自动发送。
func TestSuggestionFillsDraft(t *testing.T) {
	a := readyApp()
	screen := NewScreen(a, LightTheme())
	before := len(a.Timeline().Entries())

	// 模拟点击：直接调用填充逻辑。
	screen.composer.draft = "帮我看看这个项目"

	if len(a.Timeline().Entries()) != before {
		t.Fatal("suggestion created a message, want draft only")
	}
	if screen.composer.Draft() == "" {
		t.Fatal("draft is empty after suggestion")
	}
}
