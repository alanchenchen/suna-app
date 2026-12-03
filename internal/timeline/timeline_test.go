package timeline

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// notify 构造一条 notification，避免测试里重复序列化。
func notify(t *testing.T, method string, params any) protocol.Notification {
	t.Helper()
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Notification{Method: method, Params: data}
}

// 同一 run 的连续 delta 必须合并到同一条目，避免 token 级重建。
func TestDeltaMerge(t *testing.T) {
	tl := New()
	for _, content := range []string{"你", "好", "，世界"} {
		tl.HandleNotification(notify(t, protocol.NotifyAgentDelta, protocol.AgentDeltaParams{
			RunID: "run-1", Kind: protocol.AgentDeltaAssistant, Content: content,
		}))
	}
	entries := tl.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if got, want := entries[0].Text, "你好，世界"; got != want {
		t.Fatalf("Text = %q, want %q", got, want)
	}
	if !entries[0].Streaming {
		t.Fatal("Streaming = false, want true while run is active")
	}
}

// assistant 与 reasoning 必须分开合并，不能互相污染。
func TestDeltaKindsIsolated(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentDelta, protocol.AgentDeltaParams{
		RunID: "run-1", Kind: protocol.AgentDeltaAssistant, Content: "回答",
	}))
	tl.HandleNotification(notify(t, protocol.NotifyAgentDelta, protocol.AgentDeltaParams{
		RunID: "run-1", Kind: protocol.AgentDeltaReasoning, Content: "思考",
	}))
	entries := tl.Entries()
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Kind != KindAssistant || entries[0].Text != "回答" {
		t.Fatalf("first = %+v, want assistant 回答", entries[0])
	}
	if entries[1].Kind != KindReasoning || entries[1].Text != "思考" {
		t.Fatalf("second = %+v, want reasoning 思考", entries[1])
	}
}

// run 进入终态时必须关闭流式光标，避免残留。
func TestRunTerminalStopsStreaming(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentDelta, protocol.AgentDeltaParams{
		RunID: "run-1", Kind: protocol.AgentDeltaAssistant, Content: "部分",
	}))
	tl.HandleNotification(notify(t, protocol.NotifyAgentRun, protocol.AgentRunParams{
		RunID: "run-1", State: protocol.AgentRunDone,
	}))
	entries := tl.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if entries[0].Streaming {
		t.Fatal("Streaming = true after done, want false")
	}
}

// 工具行必须按 ID 从 start 推进到 end，并记录耗时与结构化元数据。
func TestToolLifecycle(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentToolStart, protocol.ToolStartParams{
		ID: "call-1", Tool: "exec", Intent: "跑测试",
	}))
	entry := tl.Entries()[0]
	if entry.ToolStatus != ToolRunning {
		t.Fatalf("status = %q, want running", entry.ToolStatus)
	}

	tl.HandleNotification(notify(t, protocol.NotifyAgentToolEnd, protocol.ToolEndParams{
		ID: "call-1", Tool: "exec", Result: "ok", ResultTruncated: true, ResultBytes: 4096,
		Metadata: map[string]any{"kind": "exec", "action": "run", "exec_status": "exited", "duration_ms": 12},
	}))
	entry = tl.Entries()[0]
	if entry.ToolStatus != ToolDone {
		t.Fatalf("status = %q, want done", entry.ToolStatus)
	}
	if d := entry.ToolFeedback.ExecDurationMs; d == nil || *d != 12 {
		t.Fatalf("tool feedback = %+v, want duration of 12 ms", entry.ToolFeedback)
	}
	if entry.ToolEndedAt.IsZero() {
		t.Fatal("ToolEndedAt is zero, want set")
	}
}

// end 先于 start 到达时也要保留结果，不能丢。
func TestToolEndBeforeStart(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentToolEnd, protocol.ToolEndParams{
		ID: "call-1", Tool: "exec", Result: "ok",
	}))
	entries := tl.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	if e := entries[0]; e.ToolStatus != ToolDone || !e.ToolStartedAt.IsZero() || e.ToolEndedAt.IsZero() {
		t.Fatalf("end-only step should be complete with no start time: %+v", e)
	}
}

// interaction_resolved 必须幂等关闭残留交互。
func TestInteractionResolved(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentAskUser, protocol.AskUserParams{
		ID: "ask-1", Question: "继续？", CanReply: true,
	}))
	if tl.Interaction() == nil {
		t.Fatal("Interaction() = nil, want pending")
	}
	// 其它客户端回复、交互过期都会重复下发，重复关闭必须安全。
	for i := 0; i < 2; i++ {
		tl.HandleNotification(notify(t, protocol.NotifyAgentInteractionResolved, protocol.InteractionResolvedParams{
			ID: "ask-1",
		}))
	}
	if tl.Interaction() != nil {
		t.Fatal("Interaction() != nil after resolved, want nil")
	}
}

// 不同 ID 的 resolved 不得关闭当前交互。
func TestInteractionResolvedOtherID(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentAskUser, protocol.AskUserParams{
		ID: "ask-1", Question: "继续？", CanReply: true,
	}))
	tl.HandleNotification(notify(t, protocol.NotifyAgentInteractionResolved, protocol.InteractionResolvedParams{
		ID: "ask-2",
	}))
	if tl.Interaction() == nil {
		t.Fatal("Interaction() = nil, want still pending")
	}
}

// spawn 子工具必须归到父任务下，且父任务本身可识别。
func TestSubtaskGrouping(t *testing.T) {
	tl := New()
	tl.HandleNotification(notify(t, protocol.NotifyAgentToolStart, protocol.ToolStartParams{
		ID: "spawn-1", Tool: "spawn",
	}))
	tl.HandleNotification(notify(t, protocol.NotifyAgentToolStart, protocol.ToolStartParams{
		ID: "spawn:spawn-1:read-1", Tool: "readfile",
	}))

	roots := tl.Subtasks()
	if len(roots) != 1 || roots[0].ID != "spawn-1" {
		t.Fatalf("Subtasks() = %+v, want one spawn-1", roots)
	}
	children := tl.Children("spawn-1")
	if len(children) != 1 || children[0].ID != "spawn:spawn-1:read-1" {
		t.Fatalf("Children() = %+v, want one child", children)
	}
}

// 非子任务 ID 不得被误判。
func TestParseSubtaskID(t *testing.T) {
	tests := []struct {
		name       string
		id         string
		wantParent string
		wantChild  string
	}{
		{name: "plain call", id: "call-1", wantParent: "", wantChild: "call-1"},
		{name: "subtask child", id: "spawn:s1:c1", wantParent: "s1", wantChild: "c1"},
		{name: "malformed", id: "spawn:nope", wantParent: "", wantChild: "spawn:nope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			parent, child := parseSubtaskID(tt.id)
			if parent != tt.wantParent || child != tt.wantChild {
				t.Fatalf("parseSubtaskID(%q) = (%q, %q), want (%q, %q)",
					tt.id, parent, child, tt.wantParent, tt.wantChild)
			}
		})
	}
}
