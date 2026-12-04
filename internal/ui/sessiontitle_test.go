package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

// 标题推导必须与 TUI 一致：取首行、去礼貌前缀、截断 28 字。
func TestDeriveSessionTitle(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "plain", in: "帮我看看构建为什么失败", want: "看看构建为什么失败"},
		{name: "please help", in: "请帮我修复这个 bug", want: "修复这个 bug"},
		{name: "want", in: "我想学 Go", want: "学 Go"},
		{name: "first line only", in: "第一行\n第二行", want: "第一行"},
		{name: "trim punctuation", in: "你好，", want: "你好"},
		{name: "empty", in: "", want: ""},
		{name: "only prefix", in: "帮我", want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := deriveSessionTitle(tt.in); got != tt.want {
				t.Fatalf("deriveSessionTitle(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

// 超长标题必须截断并加省略号。
func TestDeriveSessionTitleTruncates(t *testing.T) {
	long := "这是一段非常长的用户输入用来测试标题截断逻辑是否按预期工作并且不会超过二十八个字符"
	got := deriveSessionTitle(long)
	runes := []rune(got)
	if len(runes) > 29 {
		t.Fatalf("title length = %d runes, want <= 29 (28 + ellipsis)", len(runes))
	}
	if runes[len(runes)-1] != '…' {
		t.Fatalf("title = %q, want trailing ellipsis", got)
	}
}

// 只有标题为空或等于 cwd 默认值时才自动生成，避免覆盖用户改过的标题。
func TestShouldAutoTitle(t *testing.T) {
	tests := []struct {
		name string
		info protocol.SessionInfo
		want bool
	}{
		{name: "empty title", info: protocol.SessionInfo{CWD: "/Users/me/project"}, want: true},
		{name: "title equals cwd base", info: protocol.SessionInfo{Title: "project", CWD: "/Users/me/project"}, want: true},
		{name: "custom title", info: protocol.SessionInfo{Title: "我的对话", CWD: "/Users/me/project"}, want: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shouldAutoTitle(tt.info); got != tt.want {
				t.Fatalf("shouldAutoTitle(%+v) = %v, want %v", tt.info, got, tt.want)
			}
		})
	}
}

// 侧栏展示名优先标题，其次 cwd，最后 ID。
func TestSessionLabel(t *testing.T) {
	tests := []struct {
		name string
		info protocol.SessionInfo
		want string
	}{
		{name: "title wins", info: protocol.SessionInfo{Title: "对话", CWD: "/a/b"}, want: "对话"},
		{name: "cwd fallback", info: protocol.SessionInfo{CWD: "/Users/me/project"}, want: "project"},
		{name: "id fallback", info: protocol.SessionInfo{ID: "abcdef123456"}, want: "abcdef12"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := sessionLabel(tt.info); got != tt.want {
				t.Fatalf("sessionLabel(%+v) = %q, want %q", tt.info, got, tt.want)
			}
		})
	}
}

// 默认标题处理根目录与空 cwd。
func TestDefaultSessionTitle(t *testing.T) {
	tests := []struct {
		cwd  string
		want string
	}{
		{"/Users/me/project", "project"},
		{"/", "session"},
		{"", "session"},
	}
	for _, tt := range tests {
		if got := defaultSessionTitle(tt.cwd); got != tt.want {
			t.Fatalf("defaultSessionTitle(%q) = %q, want %q", tt.cwd, got, tt.want)
		}
	}
}

// 工具行展开状态默认关闭。
func TestToolExpandedDefault(t *testing.T) {
	v := NewTimelineView()
	if v.expanded == nil {
		t.Fatal("expanded map is nil, want initialized")
	}
	if v.expanded["any"] {
		t.Fatal("expanded[any] = true, want false by default")
	}
}

// 展开状态表必须由外部注入，保证跨帧保持。
func TestToolExpandedShared(t *testing.T) {
	shared := make(map[string]bool)
	v := NewTimelineView()
	v.SetExpanded(shared)

	shared["tool-1"] = true
	if !v.expanded["tool-1"] {
		t.Fatal("expanded state not shared with injected map")
	}
}

// 展开行的状态文案必须覆盖所有工具状态。
//
// 断言用 locales 的实际输出，不硬编码语言：界面语言由系统决定，
// 测试不应依赖运行环境的语言设置。
func TestToolDetailStatus(t *testing.T) {
	tests := []struct {
		name string
		tool *timeline.Entry
		want string
	}{
		{name: "running", tool: &timeline.Entry{ToolStatus: timeline.ToolRunning}, want: locales.PhaseExecuting()},
		{name: "failed", tool: &timeline.Entry{ToolStatus: timeline.ToolFailed}, want: locales.ProcessFailed()},
		{name: "rejected", tool: &timeline.Entry{ToolStatus: timeline.ToolRejected}, want: locales.ProcessRejected()},
		{name: "guard", tool: &timeline.Entry{ToolStatus: timeline.ToolGuard}, want: locales.ToolGuardWaiting()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := processStatus(locales.In(""), tt.tool.ToolStatus); got != tt.want {
				t.Fatalf("status = %q, want %q", got, tt.want)
			}
		})
	}
}

// 完成的工具行必须带“完成”前缀（可能附耗时）。
func TestToolDetailStatusDone(t *testing.T) {
	want := locales.ActionDone()
	got := processStatus(locales.In(""), timeline.ToolDone)
	if len(got) < len(want) || got[:len(want)] != want {
		t.Fatalf("status = %q, want prefix %q", got, want)
	}
}

// 百分比格式化必须处理边界，并跟随 locale 的符号位置。
func TestFormatPercent(t *testing.T) {
	tests := []struct {
		in   float64
		want string
	}{
		{0, "0%"},
		{0.5, "50%"},
		{1, "100%"},
		{-1, "0%"},
		{2, "100%"},
	}
	for _, tt := range tests {
		if got := formatPercent("en", tt.in); got != tt.want {
			t.Fatalf("formatPercent(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
