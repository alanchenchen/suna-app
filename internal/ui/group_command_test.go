package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/egoist/mygo/ui"
)

// 分组展开后，每个命令行带自己的耗时，否则分不清哪条快哪条慢。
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
	// 命令本身在标题里。
	for _, want := range []string{"npm run build", "go test ./...", "120ms", "4.3s"} {
		if !tester.HasText(want) {
			t.Fatalf("%q missing from %v", want, texts)
		}
	}
}
