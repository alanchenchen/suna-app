package ui

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestChatLayoutFollowsSessionAndKeepsProgressInFlow(t *testing.T) {
	a, server := connectFake(t)
	first := prepareComposerChat(t, a, server)
	if err := a.NewChat(t.Context(), filepath.Join(t.TempDir(), "second-folder")); err != nil {
		t.Fatal(err)
	}
	second := a.CurrentSessionID()
	server.SetHistory(second, []map[string]any{{"role": "assistant", "content": "previous reply", "kind": "text"}})
	if err := a.SwitchChat(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	tt := ui.NewTesterWith(s.View, 520, 620, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetLocale("en")
	msg := locales.In("en")
	// Simulate the native control insets without creating a native window.
	tt.SetTitleBar(ui.TitleBar{Height: 60, Left: 77, Bottom: 38})
	for _, label := range []string{msg.ActionSettings(), msg.ActionSessions()} {
		r, ok := tt.Find(label)
		if !ok || r.X < 77 || r.Y < 0 || r.Y+r.H > 60 {
			t.Fatalf("%s is not in a safe title bar region: %+v", label, r)
		}
	}
	if slices.Contains(tt.Texts(), "Suna") {
		t.Fatal("duplicate title in chat")
	}
	workspaceText(t, tt, "original-chat")
	workspaceClick(t, tt, msg.ActionSessions())
	workspaceClick(t, tt, "second-folder")
	waitComposerFlow(t, s, tt, func() bool { return a.CurrentSessionID() == second })
	pushComposerEvent(t, a, server, protocol.NotifyAgentRun, protocol.AgentRunParams{SessionID: second, RunID: "r", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseModel, CanControl: true})
	tt.Frame()
	workspaceText(t, tt, "second-folder")
	prior, priorOK := tt.Find("previous reply")
	progress, progressOK := tt.Find(msg.PhasePreparingReply())
	input, inputOK := tt.Find(msg.InputPlaceholderSteering())
	if !priorOK || !progressOK || !inputOK || prior.Y >= progress.Y || progress.Y+progress.H > input.Y || input.X < sidebarWidth || input.X+input.W > 520 {
		t.Fatalf("reply/progress/input are out of order or clipped: %+v / %+v / %+v (%v)", prior, progress, input, tt.Texts())
	}
	if progress.X < sidebarWidth {
		t.Fatal("chat content escaped the sidebar")
	}
	// 工作目录现在是可点开的菜单按钮，不再是纯展示分组。
	folder := decisionAccess(t, tt, ui.RoleMenuButton, msg.CwdLabel())
	if folder.Bounds.Y+folder.Bounds.H > 60 || !tt.HasText("second-folder") {
		t.Fatalf("working folder not in the title bar: %+v", folder)
	}
}

func TestSidebarReturnsFromDraftAndFollowsBothChats(t *testing.T) {
	a, server := connectFake(t)
	for _, folder := range []string{"first-chat", "other-chat"} {
		if err := a.NewChat(t.Context(), filepath.Join(t.TempDir(), folder)); err != nil {
			t.Fatal(err)
		}
		var history []map[string]any
		for i := range 35 {
			history = append(history, map[string]any{"role": "assistant", "kind": "text", "content": fmt.Sprintf("%s reply %02d.", folder, i)})
		}
		server.SetHistory(a.CurrentSessionID(), history)
	}
	other := a.CurrentSessionID()
	first := server.Sessions()[0].ID
	if err := a.SwitchChat(t.Context(), first); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	tt := ui.NewTesterWith(s.View, 640, 620, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetLocale("en")
	msg := locales.In("en")
	workspaceClick(t, tt, msg.ActionSessions())
	assertScrollEnd(t, tt, s, "first-chat reply 34.")
	workspaceClick(t, tt, msg.JumpToTop())
	if s.chatScroll.list.AtEnd() {
		t.Fatal("fixture did not leave the bottom")
	}
	s.composer.draft = "old unsent"
	calls := len(server.Calls())
	workspaceClick(t, tt, msg.MenuNewChat())
	s.composer.draft = "new unsent"
	tt.Frame()
	if !s.composer.stagedChat || a.CurrentSessionID() != first {
		t.Fatal("new chat unexpectedly changed the Runtime attachment")
	}
	workspaceClick(t, tt, "first-chat")
	if s.composer.stagedChat || s.composer.draft != "old unsent" || len(server.Calls()) != calls {
		t.Fatalf("returning from draft: staged=%v draft=%q current=%q first=%q calls=%v", s.composer.stagedChat, s.composer.draft, a.CurrentSessionID(), first, server.Calls()[calls:])
	}
	assertScrollEnd(t, tt, s, "first-chat reply 34.")
	workspaceClick(t, tt, msg.MenuNewChat())
	if s.composer.draft != "new unsent" {
		t.Fatal("the parked new draft was lost")
	}
	workspaceClick(t, tt, "other-chat")
	waitComposerFlow(t, s, tt, func() bool { return !s.composer.stagedChat && a.CurrentSessionID() == other })
	assertScrollEnd(t, tt, s, "other-chat reply 34.")
	workspaceClick(t, tt, msg.JumpToTop())
	workspaceClick(t, tt, "first-chat")
	waitComposerFlow(t, s, tt, func() bool { return a.CurrentSessionID() == first })
	assertScrollEnd(t, tt, s, "first-chat reply 34.")
}

func TestSidebarAnimatesInPlaceAndRespectsReduceMotion(t *testing.T) {
	a, server := connectFake(t)
	_ = prepareComposerChat(t, a, server)
	if err := a.NewChat(t.Context(), filepath.Join(t.TempDir(), "second-chat")); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	tt := ui.NewTester(s.View, 720, 700)
	msg := locales.In("en")
	tt.SetLocale("en")
	tt.SetTitleBar(ui.TitleBar{Height: 60, Left: 77})
	before := composerControl(t, tt, msg.ActionSessions())
	if before.X < 77 || before.X > 120 || before.H < 32 {
		t.Fatalf("sidebar toggle is not a visible left-side control: %+v", before)
	}
	workspaceClick(t, tt, msg.ActionSessions())
	tt.Advance(50 * time.Millisecond)
	if s.sidebarExtent <= 0 || s.sidebarExtent >= sidebarWidth {
		t.Fatalf("expected an intermediate width, got %v", s.sidebarExtent)
	}
	tt.Advance(200 * time.Millisecond)
	if s.sidebarExtent != sidebarWidth || composerControl(t, tt, msg.ActionSessions()) != before {
		t.Fatal("opening moved the toggle or missed the final width")
	}
	workspaceClick(t, tt, msg.ActionSessions())
	tt.Advance(200 * time.Millisecond)
	if s.sidebarExtent != 0 || composerControl(t, tt, msg.ActionSessions()) != before {
		t.Fatal("closing moved the toggle or left a visible sidebar")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	workspaceClick(t, tt, msg.ActionSessions())
	if s.sidebarExtent != sidebarWidth {
		t.Fatal("reduced motion should open the sidebar immediately")
	}
}
