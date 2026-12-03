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
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"  /usr/bin/git --example <API_KEY>", "git"},
		{"python3\t/path/to/private data", "python3"},
		{"GIT.EXE <API_KEY>", "git"},
		{"Kubectl.exe <API_KEY>", ""},
		{"env EXAMPLE=<API_KEY> git", ""},
		{"'/usr/bin/git' <API_KEY>", ""},
		{"./git <API_KEY>", ""},
		{"git;other", ""},
		{"git\nother", ""},
		{"unlisted-example <API_KEY>", ""},
		{strings.Repeat("x", 200), ""},
		{strings.Repeat(" ", 62) + "git-more", ""},
		{"git " + strings.Repeat("x", 200), "git"},
	} {
		if got := safeCommandExecutable(tc.command); got != tc.want {
			t.Errorf("safeCommandExecutable(%q) = %q, want %q", tc.command, got, tc.want)
		}
	}
	msg := locales.In("en")
	entry := &timeline.Entry{ID: "command", Tool: "exec", ToolStatus: timeline.ToolRunning,
		ToolParams: map[string]any{"action": "run", "background": true, "command": "git --example <API_KEY>", "env": map[string]any{"EXAMPLE": "private data"}}}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), Row{category: processCommands, Tools: []*timeline.Entry{entry}})
	}, 400, 140)
	assertProcessPlainRow(t, tt, msg.ProcessBackgroundCommand()+" · git", msg.PhaseExecuting())
	entry.ToolParams["action"] = "status"
	tt.Frame()
	assertProcessPlainRow(t, tt, msg.ProcessCheckJob(), msg.PhaseExecuting())
	entry.ToolParams["action"] = "stop"
	tt.Frame()
	assertProcessPlainRow(t, tt, msg.ProcessStopJob(), msg.PhaseExecuting())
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
	titleNode := decisionAccess(t, tt, ui.RoleText, title)
	stateNode := decisionAccess(t, tt, ui.RoleText, state)
	if stateNode.Bounds.X <= titleNode.Bounds.X || stateNode.Bounds.Y >= titleNode.Bounds.Y+titleNode.Bounds.H {
		t.Fatalf("title and state should be on the same line: %+v, %+v", titleNode, stateNode)
	}
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleDisclosure || node.Focusable || strings.Contains(node.Name+node.Description+node.Value, "private data") {
			t.Errorf("unexpected interactivity or private fields in a plain tool row: %+v", node)
		}
	}
	for _, text := range tt.Texts() {
		if text != title && text != state {
			t.Errorf("unexpected text in a plain tool row: %q", text)
		}
	}
}

func TestProcessSubtaskDescriptionIsBoundedPlainTaskText(t *testing.T) {
	for _, tc := range []struct {
		task any
		want string
	}{
		{"  Summarize  notes from the meeting.  ", "Summarize notes from the meeting."},
		{"整理会议笔记，列出后续事项。", "整理会议笔记，列出后续事项。"},
		{"Goal: Summarize the notes.\r\n\r\n* Highlight decisions.\r\n2. List next steps.", "Goal: Summarize the notes.\n\n- Highlight decisions.\n2. List next steps."},
		{"整理会议笔记：\n• 列出后续事项。", "整理会议笔记：\n- 列出后续事项。"},
		{strings.Repeat("笔", processTaskDescriptionRunes), strings.Repeat("笔", processTaskDescriptionRunes)},
		{strings.Repeat("笔", processTaskDescriptionRunes+10), strings.Repeat("笔", processTaskDescriptionRunes-1) + "…"},
		{strings.Repeat("List next steps.\n", 10), strings.Repeat("List next steps.\n", 7) + "List next steps.…"},
		{"Check the API key in the notes", ""},
		{"请查看密码", ""},
		{"Use <API_KEY>", ""},
		{"Check https://api.example.com", ""},
		{"Check api.example.com", ""},
		{"Check /docs/notes", ""},
		{"Summarize results\nContext: private notes\nDo not echo the rest", "Summarize results…"},
		{"Summarize results\nCheck /docs/notes", "Summarize results…"},
		{"Summarize results\nUse the API\nkey from above", ""},
		{"Summarize results\nUse test-token", ""},
		{"**Review** notes", ""},
		{"Review \u202enotes", ""},
		{"Review " + strings.Repeat("x", 30), ""},
		{strings.Repeat("笔", 3000), ""},
		{"Summarize\xFF notes", ""},
		{[]string{"Summarize notes"}, ""},
	} {
		if got := subtaskDescription(tc.task); got != tc.want || !utf8.ValidString(got) || utf8.RuneCountInString(got) > processTaskDescriptionRunes {
			t.Errorf("subtaskDescription(%q) = %q, want %q", tc.task, got, tc.want)
		}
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
