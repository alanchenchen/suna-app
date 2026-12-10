package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/egoist/mygo/ui"
)

// exec 有 intent 时标题只显示 intent：类别由行首图标承担。
func TestToolTitleUsesIntentAlone(t *testing.T) {
	entry := &timeline.Entry{ID: "a", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
		ToolParams: map[string]any{"command": "go test ./..."}, Intent: "运行测试"}
	if got := toolTitle("zh-Hans", entry); got != "运行测试" {
		t.Fatalf("title = %q, want the intent alone", got)
	}
	// 没有 intent 时必须保留操作名，否则这一行只剩状态。
	entry.Intent = ""
	if got := toolTitle("zh-Hans", entry); got != "运行命令" {
		t.Fatalf("title = %q, want the operation name", got)
	}
	// 其他工具保留「操作 · 目标」：文件名比意图更具体。
	file := &timeline.Entry{ID: "b", Kind: timeline.KindTool, Tool: "readfile", ToolStatus: timeline.ToolDone,
		ToolParams: map[string]any{"path": "/x/go.mod"}}
	if got := toolTitle("zh-Hans", file); got != "读取文件 · go.mod" {
		t.Fatalf("title = %q", got)
	}
}

// 流式回复末尾带光标，完成后消失。
func TestStreamingCursorFollowsReply(t *testing.T) {
	entry := &timeline.Entry{ID: "a", Kind: timeline.KindAssistant, Text: "partial", Streaming: true}
	tt := ui.NewTester(func(c *ui.Context) { NewTimelineView().assistantRow(c, LightTheme(), entry, nil) }, 400, 200)
	tt.SetLocale("zh-Hans")
	// 光标隔半周期闪一次，单帧可能恰好是灭的；跑完一个完整周期再断言。
	shown := false
	for i := 0; i < 4; i++ {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		if tt.HasText("partial" + streamingCursor) {
			shown = true
			break
		}
	}
	if !shown {
		t.Fatalf("no cursor across a full blink cycle: %q", tt.Texts())
	}
	entry.Streaming = false
	tt.Frame()
	for _, text := range tt.Texts() {
		if strings.Contains(text, streamingCursor) {
			t.Fatalf("cursor left on a finished reply: %q", text)
		}
	}
}

// Reduce Motion 下光标常亮，不排闪烁帧。
func TestStreamingCursorHonorsReduceMotion(t *testing.T) {
	tt := ui.NewTesterWith(func(c *ui.Context) {
		if got := streamingSource(c, "text"); got != "text"+streamingCursor {
			t.Errorf("reduce motion cursor = %q", got)
		}
	}, 200, 100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.Frame()
}
