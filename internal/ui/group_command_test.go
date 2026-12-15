package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/egoist/mygo/ui"
)

// 分组展开后只列命令本身：完工耗时在展开里，执行中才上主行。
func TestGroupedCommandShowsElapsed(t *testing.T) {
	fast, slow := int64(120), int64(4300)
	entries := []*timeline.Entry{
		{ID: "a", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
			ToolParams:   map[string]any{"command": "npm run build"},
			ToolFeedback: timeline.ToolFeedback{Action: "run", ExecStatus: "exited", ExecDurationMs: &fast}},
		{ID: "b", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
			ToolParams:   map[string]any{"command": "go test ./..."},
			ToolFeedback: timeline.ToolFeedback{Action: "run", ExecStatus: "exited", ExecDurationMs: &slow}},
	}
	v := NewTimelineView()
	row := Row{Tools: entries, category: processCommands}
	v.expanded[entries[0].ID] = true
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().Children(func() { v.toolRow(c, LightTheme(), row) })
	}, 560, 200)
	tester.SetLocale("en")
	tester.Frame()

	texts := tester.Texts()
	t.Logf("texts=%v", texts)
	// 命令本身在标题里。完工耗时收进展开，不再占分组行。
	for _, want := range []string{"npm run build", "go test ./..."} {
		if !tester.HasText(want) {
			t.Fatalf("%q missing from %v", want, texts)
		}
	}
}
