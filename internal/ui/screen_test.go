package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 未连接时必须显示状态页，而不是看起来正常的空聊天界面。
// 否则用户输入消息后会静默失败，不知道 Runtime 没装。
func TestScreenShowsStatusWhenNotReady(t *testing.T) {
	tests := []struct {
		name   string
		status app.Status
		want   string
	}{
		{name: "connecting", status: app.StatusConnecting, want: locales.StatusConnecting()},
		{name: "not installed", status: app.StatusNotInstalled, want: locales.StatusRuntimeRequired()},
		{name: "incompatible", status: app.StatusIncompatible, want: locales.StatusIncompatible()},
		{name: "failed", status: app.StatusFailed, want: locales.StatusConnectFailed()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			a := app.New()
			a.SetStatusForPreview(tt.status, &app.Failure{Status: tt.status, Message: "boom"})
			screen := NewScreen(a, LightTheme())
			tester := ui.NewTester(screen.View, 720, 860)
			if !tester.HasText(tt.want) {
				t.Fatalf("missing %q in %q", tt.want, tester.Texts())
			}
		})
	}
}

// 就绪且无消息时显示空状态引导。
func TestScreenEmptyStateWhenReady(t *testing.T) {
	a := readyApp()
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	for _, want := range []string{"Suna", locales.EmptyPrompt()} {
		if !tester.HasText(want) {
			t.Fatalf("missing %q in %q", want, tester.Texts())
		}
	}
}

// Clicking a suggestion fills the draft without sending or creating a session.
func TestScreenSuggestionClickFillsDraft(t *testing.T) {
	a, server := connectFake(t)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	before := len(server.Calls())
	want := locales.SuggestionProject()
	if err := tester.Click(want); err != nil {
		t.Fatal(err)
	}
	if got := screen.composer.Draft(); got != want {
		t.Fatalf("draft = %q, want %q", got, want)
	}
	if len(server.Calls()) != before || len(a.Timeline().Entries()) != 0 || a.CurrentSessionID() != "" {
		t.Fatalf("suggestion sent or created a chat: calls=%v, session=%q", server.Calls()[before:], a.CurrentSessionID())
	}
}

// 未安装状态必须给出安装入口，不能只显示错误文字。
func TestStatusScreenOffersInstall(t *testing.T) {
	a := app.New()
	a.SetStatusForPreview(app.StatusNotInstalled, nil)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	for _, want := range []string{locales.ActionInstall(), locales.ActionInstalledRetry()} {
		if !tester.HasText(want) {
			t.Fatalf("missing %q in %q", want, tester.Texts())
		}
	}
}

// 工具名相同的紧邻调用合并，不同名称的调用各占一行。
func TestBuildRowsMergesTools(t *testing.T) {
	entries := []*timelineEntry{
		{ID: "u1", Kind: kindUser, Text: "你好"},
		{ID: "t1", Kind: kindTool, Tool: "readfile"},
		{ID: "t2", Kind: kindTool, Tool: "readfile"},
		{ID: "t3", Kind: kindTool, Tool: "listdir"},
		{ID: "a1", Kind: kindAssistant, Text: "完成"},
		{ID: "t4", Kind: kindTool, Tool: "exec"},
	}
	rows := BuildRows(entries)
	if len(rows) != 5 {
		t.Fatalf("rows = %d, want 5 (user, merged reads, folder listing, assistant, command)", len(rows))
	}
	if len(rows[1].Tools) != 2 {
		t.Fatalf("merged tools = %d, want 2", len(rows[1].Tools))
	}
	if len(rows[2].Tools) != 1 || len(rows[4].Tools) != 1 {
		t.Fatalf("folder listing or trailing command did not get its own row: %+v", rows)
	}
}

// 子任务的内部工具不进入主时间线，只由父条目代表。
func TestBuildRowsSkipsSubtaskChildren(t *testing.T) {
	entries := []*timelineEntry{
		{ID: "spawn-1", Kind: kindTool, Tool: "spawn"},
		{ID: "spawn:spawn-1:c1", Kind: kindTool, Tool: "readfile", SubtaskParent: "spawn-1"},
	}
	rows := BuildRows(entries)
	if len(rows) != 1 || len(rows[0].Tools) != 1 {
		t.Fatalf("rows = %+v, want one row with the spawn tool only", rows)
	}
}

// 测试里用的别名，避免与 timeline 包名冲突。
type timelineEntry = timeline.Entry

const (
	kindUser      = timeline.KindUser
	kindAssistant = timeline.KindAssistant
	kindTool      = timeline.KindTool
)
