package ui

import (
	"fmt"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// 用户上滚阅读历史时发消息，视口必须回到末尾：否则看不到自己刚发的那条。
//
// 必须走已附着的会话：新建会话会重置滚动，掩盖这个 bug。
func TestScrollReturnsToEndAfterSending(t *testing.T) {
	a, server := connectFake(t)
	prior := prepareComposerChat(t, a, server)

	// 用足够多的历史撑出可滚动的高度。
	messages := make([]protocol.SnapshotMessage, defaultVisibleRows+loadMoreRows+5)
	for i := range messages {
		messages[i] = protocol.SnapshotMessage{
			Role: "user", Kind: protocol.SnapshotKindText,
			Content: fmt.Sprintf("History message %d", i),
		}
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session:  protocol.SessionInfo{ID: prior},
		Messages: messages,
	})

	screen := NewScreen(a, LightTheme())
	tt := newScrollTester(screen)
	assertScrollEnd(t, tt, screen, fmt.Sprintf("History message %d", len(messages)-1))

	// 上滚到历史里，确认已经离开末尾。
	tt.Scroll(210, 180, 0, -600)
	tt.Frame()
	if screen.chatScroll.list.AtEnd() {
		t.Fatal("scrolling up did not leave the end")
	}
	if !tt.HasText(locales.JumpToBottom()) {
		t.Fatal("missing jump-to-bottom chip after scrolling up")
	}

	// 输入并发送，走真实 composer 路径。
	tt.Type("sent while reading history")
	if err := tt.Click(locales.ActionSend()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 200 && screen.composer.busy(); i++ {
		tt.Frame()
	}
	if screen.composer.busy() {
		t.Fatal("composer stayed busy after sending")
	}

	if !screen.chatScroll.list.AtEnd() {
		t.Fatalf("sending did not return to the end (offset %.1f/%.1f)",
			screen.chatScroll.position.Y, screen.chatScroll.position.MaxY)
	}
	if tt.HasText(locales.JumpToBottom()) {
		t.Fatal("jump-to-bottom chip still shown after sending")
	}
}

// 补充说明（steer）同样回到末尾。
func TestScrollReturnsToEndAfterSteering(t *testing.T) {
	a, server := connectFake(t)
	prior := prepareComposerChat(t, a, server)
	messages := make([]protocol.SnapshotMessage, defaultVisibleRows+loadMoreRows+5)
	for i := range messages {
		messages[i] = protocol.SnapshotMessage{
			Role: "user", Kind: protocol.SnapshotKindText,
			Content: fmt.Sprintf("History message %d", i),
		}
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session:  protocol.SessionInfo{ID: prior},
		Messages: messages,
	})

	screen := NewScreen(a, LightTheme())
	tt := newScrollTester(screen)
	assertScrollEnd(t, tt, screen, fmt.Sprintf("History message %d", len(messages)-1))

	tt.Scroll(210, 180, 0, -600)
	tt.Frame()
	if screen.chatScroll.list.AtEnd() {
		t.Fatal("scrolling up did not leave the end")
	}

	// steer 需要活跃且可控制的 run。
	pushComposerEvent(t, a, server, protocol.NotifyAgentRun, protocol.AgentRunParams{
		SessionID: prior, RunID: "r-steer", State: protocol.AgentRunRunning,
		Phase: protocol.AgentRunPhaseModel, CanControl: true,
	})
	tt.Frame()
	screen.steer("a note while reading history")
	for i := 0; i < 200 && screen.composer.busy(); i++ {
		tt.Frame()
	}
	if !screen.chatScroll.list.AtEnd() {
		t.Fatalf("steering did not return to the end (offset %.1f/%.1f)",
			screen.chatScroll.position.Y, screen.chatScroll.position.MaxY)
	}
}
