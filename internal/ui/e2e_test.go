package ui

import (
	"context"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 端到端 UI 流程测试：用 fake Runtime 驱动真实 App + Screen。
//
// 这些测试不依赖真实 Runtime、网络或凭据，验证从连接、发消息到
// 事件渲染的完整链路。

// connectFake 启动 fake Runtime 并让 App 连上它。
func connectFake(t *testing.T) (*app.App, *fakeruntime.Server) {
	t.Helper()
	server := fakeruntime.New(t)
	a := app.New()
	a.SetEndpointForTest(server.Endpoint())

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatalf("Connect() = %v, want nil", err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a, server
}

// 连接成功后状态必须是 ready，且界面显示空状态引导。
func TestE2EConnectShowsEmptyState(t *testing.T) {
	a, _ := connectFake(t)
	if got := a.Status(); got != app.StatusReady {
		t.Fatalf("Status() = %v, want ready", got)
	}

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	if !tester.HasText(locales.EmptyPrompt()) {
		t.Fatalf("missing empty state in %q", tester.Texts())
	}
}

// 发送消息必须创建会话、调用 sendMessage，并本地渲染用户消息。
func TestE2ESendMessage(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatalf("StartChat() = %v", err)
	}
	if a.CurrentSessionID() == "" {
		t.Fatal("CurrentSessionID() is empty after StartChat")
	}

	control := a.Control()
	if control == nil {
		t.Fatal("Control() is nil")
	}
	parts := messageParts("你好", nil)
	if err := control.Send(ctx, "msg-1", parts); err != nil {
		t.Fatalf("Send() = %v", err)
	}

	// fake Runtime 必须收到文本。
	waitFor(t, func() bool {
		for _, got := range server.Messages() {
			if got == "你好" {
				return true
			}
		}
		return false
	}, "server did not receive message")

	// 本地时间线必须已有用户消息。
	entries := a.Timeline().Entries()
	if len(entries) == 0 {
		t.Fatal("timeline is empty after Send")
	}
	if entries[0].Text != "你好" {
		t.Fatalf("entry text = %q, want 你好", entries[0].Text)
	}
}

// 助手 delta 必须渲染到界面。
func TestE2EAssistantDelta(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}

	server.Push("agent.delta", map[string]any{
		"run_id": "run-1", "kind": "assistant", "content": "这是回复",
	})
	// 流式结束后 Stream 才渲染完整文本：未结束时只绘制已闭合的块。
	server.Push("agent.run", map[string]any{
		"run_id": "run-1", "state": "done",
	})
	waitFor(t, func() bool {
		for _, entry := range a.Timeline().Entries() {
			if entry.Text == "这是回复" && !entry.Streaming {
				return true
			}
		}
		return false
	}, "assistant delta not applied")

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	if !tester.HasText("这是回复") {
		t.Fatalf("missing reply in %q", tester.Texts())
	}
}

// Guard 确认必须渲染为决策卡。
func TestE2EGuardCard(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}

	server.Push("agent.guard_confirm", map[string]any{
		"id": "g1", "tool": "exec",
		"params":    map[string]any{"command": "npm publish"},
		"reason":    "禁止发布 npm 包",
		"can_reply": true,
	})
	waitFor(t, func() bool { return a.Timeline().Interaction() != nil }, "guard not applied")

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	for _, want := range []string{locales.GuardTitle(), "exec", "禁止发布 npm 包", locales.ActionAllow(), locales.ActionReject()} {
		if !tester.HasText(want) {
			t.Fatalf("missing %q in %q", want, tester.Texts())
		}
	}
}

// 工具事件必须合并成一行摘要。
func TestE2EToolRow(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}

	server.Push("agent.tool_start", map[string]any{
		"id": "t1", "tool": "readfile", "intent": "读取构建脚本",
	})
	server.Push("agent.tool_end", map[string]any{
		"id": "t1", "tool": "readfile", "result": "ok",
	})
	waitFor(t, func() bool {
		for _, entry := range a.Timeline().Entries() {
			if entry.Tool == "readfile" && entry.ToolStatus == "done" {
				return true
			}
		}
		return false
	}, "tool events not applied")

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	if !tester.HasText(locales.In("en").ProcessReadFile()) || tester.HasText("读取构建脚本") {
		t.Fatalf("missing readable action or leaked tool intent in %q", tester.Texts())
	}
}

// 会话切换必须重建时间线。
func TestE2ESwitchSession(t *testing.T) {
	a, _ := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/one"); err != nil {
		t.Fatal(err)
	}
	firstID := a.CurrentSessionID()

	if err := a.NewChat(ctx, "/tmp/two"); err != nil {
		t.Fatal(err)
	}
	secondID := a.CurrentSessionID()
	if secondID == firstID {
		t.Fatalf("NewChat did not change session: still %q", secondID)
	}

	if err := a.SwitchChat(ctx, firstID); err != nil {
		t.Fatalf("SwitchChat() = %v", err)
	}
	if got := a.CurrentSessionID(); got != firstID {
		t.Fatalf("CurrentSessionID() = %q, want %q", got, firstID)
	}
}

// 清空会话后必须回到空状态。
func TestE2EClearChat(t *testing.T) {
	a, _ := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearChat(ctx); err != nil {
		t.Fatalf("ClearChat() = %v", err)
	}
	if got := a.CurrentSessionID(); got != "" {
		t.Fatalf("CurrentSessionID() = %q after ClearChat, want empty", got)
	}

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	if !tester.HasText(locales.EmptyPrompt()) {
		t.Fatalf("missing empty state after clear in %q", tester.Texts())
	}
}

// An unknown notification must not prevent subsequent known events from being applied.
func TestE2EUnknownEventKeepsConnection(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}
	server.Push("future.unknown_event", map[string]any{"session_id": a.CurrentSessionID()})
	server.Push("session.user_message", map[string]any{
		"session_id": a.CurrentSessionID(), "message_id": "after-unknown",
		"parts": []map[string]any{{"type": "text", "text": "after unknown event"}},
	})
	waitFor(t, func() bool {
		for _, entry := range a.Timeline().Entries() {
			if entry.Text == "after unknown event" {
				return true
			}
		}
		return false
	}, "known event after unknown event was not applied")
	if got := a.Status(); got != app.StatusReady {
		t.Fatalf("status after unknown event = %v, want ready", got)
	}
}

// waitFor 轮询等待条件成立，超时则失败。
func waitFor(t *testing.T, cond func() bool, message string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal(message)
}
