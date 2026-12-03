package ui

import (
	"fmt"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 只滚到历史顶部时显示加载入口，点击才扩展可见窗口。
func TestLoadEarlier(t *testing.T) {
	a := readyApp()
	messages := make([]protocol.SnapshotMessage, 0, 500)
	for i := 0; i < 500; i++ {
		messages = append(messages, protocol.SnapshotMessage{
			Role:    "user",
			Content: fmt.Sprintf("消息 %d", i),
			Kind:    protocol.SnapshotKindText,
		})
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session:  protocol.SessionInfo{ID: "s1"},
		Messages: messages,
	})

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	label := locales.LoadEarlier()
	if tester.HasText(label) || screen.tl.visibleRows != defaultVisibleRows {
		t.Fatal("older history must not show or load at the bottom")
	}
	workspaceClick(t, tester, locales.JumpToTop())
	if !tester.HasText(label) || screen.tl.visibleRows != defaultVisibleRows {
		t.Fatalf("expected the load-earlier entry at the top without loading: %q", tester.Texts())
	}

	// 点击后窗口扩大。
	before := screen.tl.visibleRows
	rect, ok := tester.Find(label)
	if !ok {
		t.Fatal("load-earlier element not found")
	}
	if center := rect.X + rect.W/2; center < 358 || center > 362 {
		t.Fatalf("load-earlier entry not centered: %+v", rect)
	}
	tester.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)

	if screen.tl.visibleRows != before+loadMoreRows {
		t.Fatalf("expected exactly one page, got %d rows", screen.tl.visibleRows)
	}
	// List may build an overscan row above the viewport; it must not be visible or clickable.
	if button, ok := tester.AccessByRole(ui.RoleButton, label); ok && !button.Offscreen {
		t.Fatalf("load-earlier action still visible after loading: %+v", button.Bounds)
	}
	workspaceClick(t, tester, locales.JumpToTop())
	workspaceClick(t, tester, label)
	if screen.tl.visibleRows != len(messages) || tester.HasText(label) {
		t.Fatalf("last partial page should remove the action, got %d rows", screen.tl.visibleRows)
	}
}

// 消息数不超过上限时不显示加载入口。
func TestNoLoadEarlierWhenFits(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: "只有一条", Kind: protocol.SnapshotKindText},
		},
	})
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if label := locales.LoadEarlier(); tester.HasText(label) {
		t.Fatalf("unexpected load-earlier entry %q", label)
	}
}
