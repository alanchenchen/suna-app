package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 压缩期间不能发消息，但 Runtime 允许取消，所以停止按钮必须可用。
func TestComposerStopsCompactingRun(t *testing.T) {
	a, server := connectFake(t)
	session := prepareComposerChat(t, a, server)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	tester.SetLocale("en")
	tester.Frame()

	// 压缩中的 run：Phase 是 compact，CanControl 为真。
	pushComposerEvent(t, a, server, protocol.NotifyAgentRun, protocol.AgentRunParams{
		SessionID: session, RunID: "r-compact", State: protocol.AgentRunRunning,
		Phase: protocol.AgentRunPhaseCompact, CanControl: true,
	})
	tester.Frame()

	stop := locales.ActionStop()
	if !tester.HasText(stop) {
		t.Fatalf("no stop button while compacting: %v", tester.Texts())
	}
	if _, ok := tester.Find(stop); !ok {
		t.Fatal("stop button not rendered")
	}

	// 输入必须仍然被挡住：压缩中不能发消息。
	if !screen.composer.inputBlocked(a.Timeline().Run(), false) {
		t.Fatal("input was not blocked while compacting")
	}

	// 取消路径确实拿得到这个 run。
	run, control := screen.composerRunAction()
	if run == nil || control == nil || run.ID != "r-compact" {
		t.Fatalf("compact run not cancellable: run=%v control=%v", run, control)
	}
}
