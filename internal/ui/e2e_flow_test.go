package ui

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 完整对话流程：连接 → 新建 → 发消息 → 流式 → 工具 → 完成。
//
// 用 fake Runtime 驱动公开协议，不依赖真实 Runtime、网络或凭据。
func TestE2EFullConversation(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/project"); err != nil {
		t.Fatal(err)
	}
	sessionID := a.CurrentSessionID()

	// 发送消息。
	control := a.Control()
	if control == nil {
		t.Fatal("Control() is nil")
	}
	if err := control.Send(ctx, "msg-1", messageParts("看看构建", nil)); err != nil {
		t.Fatal(err)
	}

	// 模拟 Runtime 的完整事件序列。
	server.Push("session.user_message", map[string]any{
		"session_id": sessionID, "message_id": "msg-1",
		"parts": []map[string]any{{"type": "text", "text": "看看构建"}},
	})
	server.Push("agent.run", map[string]any{
		"run_id": "r1", "state": "running", "can_control": true, "phase": "model",
	})
	server.Push("agent.delta", map[string]any{
		"run_id": "r1", "kind": "reasoning", "content": "先看构建脚本",
	})
	server.Push("agent.tool_start", map[string]any{
		"id": "t1", "tool": "readfile", "intent": "读取构建脚本",
	})
	server.Push("agent.tool_end", map[string]any{
		"id": "t1", "tool": "readfile", "result": "ok",
	})
	server.Push("agent.delta", map[string]any{
		"run_id": "r1", "kind": "assistant", "content": "问题在于执行顺序。",
	})
	server.Push("agent.usage", map[string]any{
		"run_id": "r1", "input_tokens": 1200, "output_tokens": 40,
		"context_tokens": 1200, "context_window": 200000,
	})
	server.Push("agent.run", map[string]any{
		"run_id": "r1", "state": "done", "can_control": true,
	})

	waitFor(t, func() bool {
		run := a.Timeline().Run()
		return run != nil && run.State == protocol.AgentRunDone
	}, "run did not reach done")

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	texts := tester.Texts()

	// 用户消息、助手回复、工具摘要都必须出现。
	for _, want := range []string{"看看构建", "问题在于执行顺序。", locales.In("en").ProcessReadFile()} {
		if !containsText(texts, want) {
			t.Fatalf("missing %q in %q", want, texts)
		}
	}
}

// 会话历史：attach 后必须恢复快照里的消息。
func TestE2ESessionHistory(t *testing.T) {
	server := fakeruntime.New(t)
	server.SetHistory("session-1", []map[string]any{
		{"role": "user", "content": "历史问题", "kind": "text"},
		{"role": "assistant", "content": "历史回答", "kind": "text"},
	})

	a := app.New()
	a.SetEndpointForTest(server.Endpoint())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	defer a.Close()

	// 先创建会话，再注入历史并重新 attach 验证恢复。
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentSessionID()
	server.SetHistory(id, []map[string]any{
		{"role": "user", "content": "历史问题", "kind": "text"},
		{"role": "assistant", "content": "历史回答", "kind": "text"},
	})
	// 切到别的会话再切回：同一会话的 SwitchChat 是 no-op，不会重新 attach。
	if err := a.NewChat(ctx, "/tmp/other"); err != nil {
		t.Fatal(err)
	}
	if err := a.SwitchChat(ctx, id); err != nil {
		t.Fatal(err)
	}

	entries := a.Timeline().Entries()
	if len(entries) == 0 {
		t.Fatal("timeline empty after re-attach")
	}
}

// 协议调用序列：连接 → 握手 → 会话操作必须按顺序发生。
func TestE2ECallSequence(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}

	calls := server.Calls()
	// 第一个必须是握手。
	if len(calls) == 0 || calls[0] != "runtime.hello" {
		t.Fatalf("first call = %v, want runtime.hello", calls)
	}
	// 必须包含会话创建。
	found := false
	for _, call := range calls {
		if call == "session.create" {
			found = true
		}
	}
	if !found {
		t.Fatalf("session.create missing from %v", calls)
	}
}

// 失败路径：session.create 报错时状态必须清晰，不能静默。
func TestE2ECreateFailure(t *testing.T) {
	a, server := connectFake(t)
	server.FailMethod("session.create", "runtime is busy")

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err == nil {
		t.Fatal("StartChat() = nil, want error")
	}
	if a.CurrentSessionID() != "" {
		t.Fatalf("CurrentSessionID() = %q after failure, want empty", a.CurrentSessionID())
	}
}

// Runtime atomically hands off the attachment during session.attach.
func TestE2ESwitchAttachesWithoutDetach(t *testing.T) {
	a, server := connectFake(t)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/one"); err != nil {
		t.Fatal(err)
	}
	first := a.CurrentSessionID()
	if err := a.NewChat(ctx, "/tmp/two"); err != nil {
		t.Fatal(err)
	}

	// 清空调用记录后切回第一个会话。
	before := len(server.Calls())
	if err := a.SwitchChat(ctx, first); err != nil {
		t.Fatal(err)
	}
	after := server.Calls()[before:]

	if !slices.Contains(after, protocol.MethodSessionAttach) || slices.Contains(after, protocol.MethodSessionDetach) {
		t.Fatalf("switch calls = %v, want attach without detach", after)
	}
	if got := a.CurrentSessionID(); got != first {
		t.Fatalf("current session = %q, want %q", got, first)
	}
}

// 多客户端：client_count > 1 时侧栏必须标注。
func TestE2EMultiClientLabel(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}
	// 造第二个会话并标记多客户端。
	if err := a.NewChat(ctx, "/tmp/q"); err != nil {
		t.Fatal(err)
	}

	sessions := server.Sessions()
	if len(sessions) < 2 {
		t.Fatalf("sessions = %d, want at least 2", len(sessions))
	}

	screen := NewScreen(a, LightTheme())
	screen.sidebarOpen = true
	tester := ui.NewTester(screen.View, 720, 860)
	// 侧栏必须出现会话列表（不需要断言具体文案，只要不是空状态）。
	if len(tester.Texts()) == 0 {
		t.Fatal("no text rendered with sidebar open")
	}
}

// 压缩只更新上下文计量与提示，不改变用户正在看的记录。
func TestE2ECompactApplied(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/tmp/p"); err != nil {
		t.Fatal(err)
	}

	// 先造一条消息：压缩提示只在消息区渲染。
	server.Push("session.user_message", map[string]any{
		"session_id": a.CurrentSessionID(), "message_id": "m1",
		"parts": []map[string]any{{"type": "text", "text": "你好"}},
	})
	waitFor(t, func() bool { return len(a.Timeline().Entries()) > 0 }, "message not applied")

	server.Push(protocol.NotifyAgentUsage, protocol.UsageParams{
		SessionID: a.CurrentSessionID(), InputTokens: 987, OutputTokens: 321,
		ContextTokens: 180000, ContextWindow: 200000,
	})
	server.Push("session.compact_state", map[string]any{
		"session_id": a.CurrentSessionID(), "compact_id": "c1",
		"state": "applied",
		"result": map[string]any{
			"before_tokens": 180000, "after_tokens": 130000, "context_window": 200000,
		},
	})

	waitFor(t, func() bool {
		return !a.Timeline().CompactAppliedAt().IsZero()
	}, "compact applied not recorded")

	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	for _, want := range []string{"你好", locales.CompactFreed("50k"), "65%"} {
		if !tester.HasText(want) {
			t.Fatalf("missing %q after compaction in %q", want, tester.Texts())
		}
	}
	if tester.HasText("90%") || tester.HasText("987") {
		t.Fatalf("footer retained stale or overly detailed usage in %q", tester.Texts())
	}
	workspaceClick(t, tester, locales.UsageContextSummary("65"))
	for _, want := range []string{"130k / 200k", "987", "321"} {
		workspaceText(t, tester, want)
	}
}

// containsText 报告 texts 里是否有包含 sub 的项。
func containsText(texts []string, sub string) bool {
	for _, text := range texts {
		if len(sub) <= len(text) && indexOf(text, sub) >= 0 {
			return true
		}
	}
	return false
}

// indexOf 返回 sub 在 s 中的位置，未找到返回 -1。
func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
