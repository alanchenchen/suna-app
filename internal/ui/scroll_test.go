package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 没有模型时必须显示添加引导，不能只显示输入框。
func TestModelSetupShownWithoutModels(t *testing.T) {
	a := readyApp()
	a.SetConfigForTest(&protocol.ConfigParams{Models: nil})

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if !tester.HasText(locales.SetupTitle()) {
		t.Fatalf("missing setup title in %q", tester.Texts())
	}
	if !tester.HasText(locales.SetupAction()) {
		t.Fatalf("missing setup action in %q", tester.Texts())
	}
	// 无模型时不该渲染输入框引导。
	if tester.HasText(locales.EmptyPrompt()) {
		t.Fatalf("empty prompt shown while setup needed: %q", tester.Texts())
	}
}

// 有模型时必须显示正常空状态，不显示添加引导。
func TestModelSetupHiddenWithModels(t *testing.T) {
	a := readyApp()
	a.SetConfigForTest(&protocol.ConfigParams{
		Models: []protocol.ConfigModel{
			{Provider: "openai", Model: "gpt-4.1"},
		},
		ActiveModel: "openai/gpt-4.1",
	})

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if tester.HasText(locales.SetupTitle()) {
		t.Fatalf("setup title shown with models configured: %q", tester.Texts())
	}
	if !tester.HasText(locales.EmptyPrompt()) {
		t.Fatalf("missing empty prompt in %q", tester.Texts())
	}
}

// 配置未加载时不能闪引导页。
func TestModelSetupWaitsForConfig(t *testing.T) {
	a := readyApp()
	// 不注入配置：Config() 返回 nil。
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if tester.HasText(locales.SetupTitle()) {
		t.Fatalf("setup shown before config loaded: %q", tester.Texts())
	}
}

// 单条 Markdown 回复也必须实测高度并能滚到首尾。
func TestScrollSingleLongReply(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Messages: []protocol.SnapshotMessage{
			{Role: "assistant", Kind: protocol.SnapshotKindText,
				Content: "First paragraph.\n\n" + strings.Repeat("This is a long paragraph that takes up space.\n\n", 35) + "Last paragraph."},
		},
	})
	screen := NewScreen(a, LightTheme())
	tt := newScrollTester(screen)
	assertScrollEnd(t, tt, screen, "Last paragraph.")
	if screen.chatScroll.position.MaxY <= 0 {
		t.Fatal("single long reply did not overflow the viewport")
	}
	if err := tt.Click(locales.JumpToTop()); err != nil {
		t.Fatal(err)
	}
	if screen.chatScroll.position.Y > 0.5 || !visibleScrollText(tt, "First paragraph.") || visibleScrollText(tt, "Last paragraph.") || tt.HasText(locales.JumpToTop()) {
		t.Fatalf("Top did not reveal the beginning (offset %.1f)", screen.chatScroll.position.Y)
	}
	if err := tt.Click(locales.JumpToBottom()); err != nil {
		t.Fatal(err)
	}
	assertScrollEnd(t, tt, screen, "Last paragraph.")
}

// 流式增量更新同一条消息；不靠消息计数，也不能抢走已上滚的视口。
func TestScrollStreamingFollow(t *testing.T) {
	a := readyApp()
	push := func(content string) {
		t.Helper()
		data, err := json.Marshal(protocol.AgentDeltaParams{RunID: "r1", Kind: protocol.AgentDeltaAssistant, Content: content})
		if err != nil {
			t.Fatal(err)
		}
		a.Timeline().HandleNotification(protocol.Notification{Method: protocol.NotifyAgentDelta, Params: data})
		a.Timeline().Flush()
	}
	push("First streamed paragraph.\n\n")
	screen := NewScreen(a, LightTheme())
	tt := newScrollTester(screen)
	tt.Advance(time.Second) // 推进 Markdown 的逐词呈现时钟。
	assertScrollEnd(t, tt, screen, "First streamed paragraph.")
	if screen.chatScroll.position.MaxY > 0.5 {
		t.Fatal("short stream overflowed the viewport")
	}

	block := strings.Repeat("Some streamed text.\n\n", 20)
	push(block + "First overflow tail.\n\n")
	tt.Frame()
	tt.Advance(time.Second)
	assertScrollEnd(t, tt, screen, "First overflow tail.")
	if screen.chatScroll.position.MaxY <= 0 {
		t.Fatal("same streaming row did not grow beyond the viewport")
	}
	push(block + "Second visible tail.\n\n")
	tt.Frame()
	tt.Advance(time.Second)
	assertScrollEnd(t, tt, screen, "Second visible tail.")

	// 在处理下一帧的滚动事件前已有增量，用户上滚必须优先。
	push(block + "Tail while reading history.\n\n")
	tt.Scroll(210, 180, 0, -150)
	tt.Advance(time.Second)
	if screen.chatScroll.list.AtEnd() || visibleScrollText(tt, "Tail while reading history.") || !tt.HasText(locales.JumpToBottom()) {
		t.Fatal("new text took over the viewport from the user's scroll")
	}
	before := screen.chatScroll.position.Y
	push(block + "New tail offscreen.\n\n")
	tt.Frame()
	tt.Advance(time.Second)
	if screen.chatScroll.position.Y != before || visibleScrollText(tt, "New tail offscreen.") {
		t.Fatalf("stream pulled the viewport away from history: %.1f -> %.1f", before, screen.chatScroll.position.Y)
	}

	tt.Scroll(210, 180, 0, 10000)
	assertScrollEnd(t, tt, screen, "New tail offscreen.")
	push(block + "Tail after resuming.\n\n")
	tt.Frame()
	tt.Advance(time.Second)
	assertScrollEnd(t, tt, screen, "Tail after resuming.")
	entries := a.Timeline().Entries()
	if len(entries) != 1 || !entries[0].Streaming {
		t.Fatal("fixture must grow the same streaming row")
	}

	// 新增一行时也应跟随到最新。
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{
		{Role: "user", Kind: protocol.SnapshotKindText, Content: "New message."},
	}})
	tt.Frame()
	assertScrollEnd(t, tt, screen, "New message.")
}

func newScrollTester(screen *Screen) *ui.Tester {
	return ui.NewTesterWith(screen.View, 420, 420, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
}

func visibleScrollText(tt *ui.Tester, text string) bool {
	r, ok := tt.Find(text)
	return ok && r.H > 0 && r.W > 0
}

func assertScrollEnd(t *testing.T, tt *ui.Tester, screen *Screen, tail string) {
	t.Helper()
	if !screen.chatScroll.list.AtEnd() || !visibleScrollText(tt, tail) || tt.HasText(locales.JumpToBottom()) {
		t.Fatalf("expected visible tail %q and no Latest button (at end: %t, offset: %.1f/%.1f); texts: %q",
			tail, screen.chatScroll.list.AtEnd(), screen.chatScroll.position.Y, screen.chatScroll.position.MaxY, tt.Texts())
	}
}

// 向前翻页应按消息 ID 锚定，而不是保留旧的滚动偏移量。
func TestScrollHistoryPagingKeepsAnchor(t *testing.T) {
	a := readyApp()
	messages := make([]protocol.SnapshotMessage, defaultVisibleRows+loadMoreRows+5)
	for i := range messages {
		messages[i] = protocol.SnapshotMessage{Role: "user", Kind: protocol.SnapshotKindText, Content: fmt.Sprintf("History message %d", i)}
	}
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{Messages: messages})
	screen := NewScreen(a, LightTheme())
	tt := newScrollTester(screen)
	assertScrollEnd(t, tt, screen, fmt.Sprintf("History message %d", len(messages)-1))
	if err := tt.Click(locales.JumpToTop()); err != nil {
		t.Fatal(err)
	}
	anchor := fmt.Sprintf("History message %d", len(messages)-defaultVisibleRows)
	before, ok := tt.Find(anchor)
	if !ok || before.H <= 0 {
		t.Fatalf("first available message %q not visible at Top", anchor)
	}
	if err := tt.Click(locales.LoadEarlier()); err != nil {
		t.Fatal(err)
	}
	after, ok := tt.Find(anchor)
	if !ok || after.H <= 0 || after.Y > before.Y || before.Y-after.Y > 28 || screen.chatScroll.position.Y <= 0.5 {
		t.Fatalf("paging lost the visible anchor: %v -> %v (offset %.1f)", before, after, screen.chatScroll.position.Y)
	}
	if err := tt.Click(locales.JumpToTop()); err != nil {
		t.Fatal(err)
	}
	if !visibleScrollText(tt, "History message 5") {
		t.Fatal("older page is not reachable")
	}
}

// 内容不足一屏时不显示跳转按钮。
func TestJumpButtonsHiddenWhenFits(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: "短", Kind: protocol.SnapshotKindText},
		},
	})
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if tester.HasText(locales.JumpToTop()) || tester.HasText(locales.JumpToBottom()) {
		t.Fatalf("jump buttons shown for short content: %q", tester.Texts())
	}
	before, ok := tester.Find("短")
	if !ok || before.H <= 0 {
		t.Fatal("short message is not visible")
	}
	tester.SetSize(720, 660)
	after, ok := tester.Find("短")
	if !ok || after.H <= 0 || before.Y-after.Y != 200 {
		t.Fatalf("short message did not stay bottom-aligned: %v -> %v", before, after)
	}
}

// 观察模式：另一个客户端拥有控制权时必须明说原因。
func TestObservingRunShowsNotice(t *testing.T) {
	a := readyApp()
	tl := a.Timeline()
	// 模拟另一个客户端在跑：run 活跃但本连接无控制权。
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1", Status: protocol.SessionStatusRunning},
		CurrentRun: &protocol.CurrentRunView{
			RunID:      "r1",
			State:      protocol.AgentRunRunning,
			CanControl: false,
		},
	})

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if !tester.HasText(locales.ObservingRun()) {
		t.Fatalf("missing observing notice in %q", tester.Texts())
	}
}

// 有控制权时不显示观察提示。
func TestOwnerRunHasNoObservingNotice(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1", Status: protocol.SessionStatusRunning},
		CurrentRun: &protocol.CurrentRunView{
			RunID:      "r1",
			State:      protocol.AgentRunRunning,
			CanControl: true,
		},
	})

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)

	if tester.HasText(locales.ObservingRun()) {
		t.Fatalf("observing notice shown while owning the run: %q", tester.Texts())
	}
}
