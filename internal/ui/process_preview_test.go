package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestProcessCommandPreviewOnlyShowsKnownExecutable(t *testing.T) {
	msg := locales.In("en")
	// exec 不再从命令里猜程序名：标题的说明位改为 Runtime 公布的 intent。
	// intent 缺失时只显示操作名，不补造。
	run := &timeline.Entry{ID: "command", Tool: "exec", ToolStatus: timeline.ToolRunning,
		ToolParams: map[string]any{"action": "run", "command": "git --example <API_KEY>"}}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), Row{category: processCommands, Tools: []*timeline.Entry{run}})
	}, 400, 140)
	// 前台 exec 可展开看完整命令，所以标题在 disclosure 的可访问名里。
	decisionAccess(t, tt, ui.RoleDisclosure, msg.ProcessRunCommand()+" · "+msg.PhaseExecuting())

	run.Intent = "Run the project tests"
	tt.Frame()
	// 有 intent 时标题只显示 intent：类别由行首图标承担，
	// 「Run command · Run the project tests」里两个 Run 在说同一件事。
	decisionAccess(t, tt, ui.RoleDisclosure, "Run the project tests · "+msg.PhaseExecuting())

	// 后台、轮询与停止同样适用：intent 描述的是这次调用要干什么，
	// 与前台/后台无关；有 intent 时它就是完整语义。
	entry := &timeline.Entry{ID: "command", Tool: "exec", ToolStatus: timeline.ToolRunning, Intent: "Run the project tests",
		ToolParams: map[string]any{"action": "run", "background": true, "command": "git --example <API_KEY>", "env": map[string]any{"EXAMPLE": "private data"}}}
	tt2 := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), Row{category: processCommands, Tools: []*timeline.Entry{entry}})
	}, 400, 140)
	assertProcessPlainRow(t, tt2, "Run the project tests", msg.PhaseExecuting())
	entry.ToolParams["action"] = "status"
	tt2.Frame()
	assertProcessPlainRow(t, tt2, "Run the project tests", msg.PhaseExecuting())
	entry.ToolParams["action"] = "stop"
	tt2.Frame()
	assertProcessPlainRow(t, tt2, "Run the project tests", msg.PhaseExecuting())
}

func TestProcessMCPNamesRenderOnlyValidatedIdentityAndState(t *testing.T) {
	msg := locales.In("en")
	entry := &timeline.Entry{ID: "extension", ToolStatus: timeline.ToolFailed,
		ToolParams: map[string]any{"query": "private data"}}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), Row{category: processExtensions, Tools: []*timeline.Entry{entry}})
	}, 400, 140)
	for _, tc := range []struct{ id, label string }{
		{"mcp__example-server__find_notes", "Find notes (Example server)"},
		{"mcp__exampleServer__readHTMLDocument", "Read HTML Document (Example Server)"},
		{"mcp____read", msg.ProcessExtensions()},
		{"mcp__example__read__extra", msg.ProcessExtensions()},
		{"mcp__example__read\u202e", msg.ProcessExtensions()},
		{"mcp__https://api.example.com__read", msg.ProcessExtensions()},
		{"mcp__example__read_token", msg.ProcessExtensions()},
		{"mcp__example__" + strings.Repeat("a", 49), msg.ProcessExtensions()},
	} {
		entry.Tool = tc.id
		tt.Frame()
		assertProcessPlainRow(t, tt, tc.label, msg.ProcessFailed())
	}
}

func assertProcessPlainRow(t *testing.T, tt *ui.Tester, title, state string) {
	t.Helper()
	for _, want := range []string{title, state} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	// 没有可展示参数的工具留在普通行：不出现 disclosure、不可聚焦。
	for _, node := range tt.AccessAll() {
		if strings.Contains(node.Name+node.Description+node.Value, "private data") {
			t.Errorf("private fields in a plain tool row: %+v", node)
		}
	}
}

// 主行摘要只取第一行，展开时给全文；两者都只做 UTF-8 校验，不过滤内容。
func TestProcessSubtaskTaskTextAndSummary(t *testing.T) {
	task := "整理会议笔记：\n- 列出后续事项。\n\nContext: 这是重构的一部分"
	if got := subtaskTaskText(task); got != task {
		t.Errorf("task text changed: %q", got)
	}
	if got := subtaskSummary(task); got != "整理会议笔记：" {
		t.Errorf("summary = %q, want first line", got)
	}
	if got := subtaskSummary("\n\n  多行  空白  \n第二行"); got != "多行 空白" {
		t.Errorf("summary = %q", got)
	}
	if subtaskTaskText(42) != "" || subtaskTaskText("坏字节\xFF") != "" {
		t.Error("non-string or invalid UTF-8 should be dropped")
	}
	// 长任务不再截断：展开要看全文。
	long := strings.Repeat("笔", 5000)
	if got := subtaskTaskText(long); got != long {
		t.Errorf("long task was truncated to %d runes", utf8.RuneCountInString(got))
	}
}

func TestProcessSubtaskModelRef(t *testing.T) {
	for _, valid := range []string{
		"example-provider/model-4.1-mini", "Example Provider/namespace/model-20251010", "示例服务商/example-model",
	} {
		if got := subtaskModelRef(valid); got != valid {
			t.Errorf("subtaskModelRef(%q) = %q, want unmodified ref", valid, got)
		}
	}
	for _, invalid := range []any{
		nil, map[string]any{"provider": "example-provider", "model": "example-model"},
		"model-only", "/model", "provider/", "provider//model", "provider/../model", "provider/model ",
		"https://api.example.com/model", "provider/model?key=<API_KEY>", "provider/test-token",
		"provider/12345678", "provider/" + strings.Repeat("x", 25), "provider/model\u202e", "provider/mo\xFFdel",
	} {
		if got := subtaskModelRef(invalid); got != "" {
			t.Errorf("subtaskModelRef(%q) = %q, want omission", invalid, got)
		}
	}
}

func TestProcessFilesystemCategoryLocalizedSeparately(t *testing.T) {
	for locale, want := range map[string]string{"en": "Filesystem", "zh-Hans": "文件系统"} {
		if got := processFilesystem.label(locale); got != want || got == processFiles.label(locale) {
			t.Errorf("filesystem group label in %s = %q, want %q", locale, got, want)
		}
	}
}
