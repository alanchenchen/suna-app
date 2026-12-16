package ui

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/egoist/mygo/ui"
)

// 两个会话让侧栏真的显示出来：滚轮滚动过之后切换侧栏，内容仍贴底。
//
// 侧栏动画每帧改变内容宽度，列表会清空已测行高重排；偏移被夹紧后
// 会被当成用户上滚，跟随就此丢失。
func TestSidebarToggleKeepsFollowAfterScrolling(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}
	if err := a.NewChat(ctx, "/tmp/q"); err != nil {
		t.Fatal(err)
	}
	_ = a.SwitchChat(ctx, a.CurrentSessionID())
	time.Sleep(50 * time.Millisecond)

	long := strings.Repeat("这是一段很长的助手回复，会在不同宽度下折成很多行，用来制造高度差异。", 8)
	msgs := make([]protocol.SnapshotMessage, 0, 60)
	for i := 0; i < 30; i++ {
		msgs = append(msgs, protocol.SnapshotMessage{Role: "user", Content: fmt.Sprintf("问%02d", i)})
		msgs = append(msgs, protocol.SnapshotMessage{Role: "assistant", Content: fmt.Sprintf("答%02d：%s", i, long)})
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: a.CurrentSessionID()}, Messages: msgs})
	_ = server

	screen := NewScreen(a, LightTheme())
	screen.sidebarOpen = false
	tester := ui.NewTester(screen.View, 720, 700)
	for i := 0; i < 10; i++ {
		tester.Frame()
		tester.Advance(50 * time.Millisecond)
	}

	// 滚轮向上再滚回底部，模拟用户滚动过。
	for i := 0; i < 3; i++ {
		tester.Wheel(360, 300, 0, -40)
		tester.Frame()
		tester.Advance(30 * time.Millisecond)
	}
	for i := 0; i < 40; i++ {
		tester.Wheel(360, 300, 0, 200)
		tester.Frame()
		tester.Advance(30 * time.Millisecond)
	}
	if !screen.chatScroll.list.AtEnd() {
		t.Fatal("fixture did not return to the end before toggling")
	}

	// 打开侧栏：内容变窄、行变高，列表重排。
	screen.sidebarOpen = true
	for i := 0; i < 30; i++ {
		tester.Frame()
		tester.Advance(16 * time.Millisecond)
	}
	if !screen.chatScroll.list.AtEnd() {
		t.Fatalf("toggling the sidebar dropped the follow: offset %.0f of %.0f",
			screen.chatScroll.position.Y, screen.chatScroll.position.MaxY)
	}

	// 关回去同样要贴底。
	screen.sidebarOpen = false
	for i := 0; i < 30; i++ {
		tester.Frame()
		tester.Advance(16 * time.Millisecond)
	}
	if !screen.chatScroll.list.AtEnd() {
		t.Fatalf("closing the sidebar dropped the follow: offset %.0f of %.0f",
			screen.chatScroll.position.Y, screen.chatScroll.position.MaxY)
	}
}

// 用户上滚之后切换侧栏，不能被拉回底部。
func TestSidebarToggleKeepsReadingPosition(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}
	if err := a.NewChat(ctx, "/tmp/q"); err != nil {
		t.Fatal(err)
	}
	_ = a.SwitchChat(ctx, a.CurrentSessionID())
	time.Sleep(50 * time.Millisecond)

	long := strings.Repeat("这是一段很长的助手回复，会在不同宽度下折成很多行，用来制造高度差异。", 8)
	msgs := make([]protocol.SnapshotMessage, 0, 60)
	for i := 0; i < 30; i++ {
		msgs = append(msgs, protocol.SnapshotMessage{Role: "user", Content: fmt.Sprintf("问%02d", i)})
		msgs = append(msgs, protocol.SnapshotMessage{Role: "assistant", Content: fmt.Sprintf("答%02d：%s", i, long)})
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: a.CurrentSessionID()}, Messages: msgs})
	_ = server

	screen := NewScreen(a, LightTheme())
	screen.sidebarOpen = false
	tester := ui.NewTester(screen.View, 720, 700)
	for i := 0; i < 10; i++ {
		tester.Frame()
		tester.Advance(50 * time.Millisecond)
	}
	for i := 0; i < 5; i++ {
		tester.Wheel(360, 300, 0, -200)
		tester.Frame()
		tester.Advance(30 * time.Millisecond)
	}
	if screen.chatScroll.list.AtEnd() {
		t.Fatal("fixture did not scroll away from the end")
	}

	screen.sidebarOpen = true
	for i := 0; i < 30; i++ {
		tester.Frame()
		tester.Advance(16 * time.Millisecond)
	}
	if screen.chatScroll.list.AtEnd() {
		t.Fatal("toggling the sidebar pulled a reader back to the end")
	}
}
