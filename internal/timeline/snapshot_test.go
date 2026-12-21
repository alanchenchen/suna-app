package timeline

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestV0323AttachSnapshotHasNoInventedDuration(t *testing.T) {
	const payload = `{
		"session":{"id":"s1","status":"running"},
		"messages":[
			{"role":"user","kind":"text","content":"question"},
			{"role":"assistant","kind":"text","content":"earlier","observed_tools":[{"name":"grep","status":"failed"}]},
			{"role":"assistant","kind":"text","content":"checking","tool_calls":[{"id":"t1","name":"readfile","arguments":"{}"}]},
			{"role":"tool","kind":"text","tool_call_id":"t1","tool_status":"completed","content":"result"}
		],
		"current_run":{"run_id":"r1","state":"running","status":"running","phase":"model",
			"reasoning_buffer":"thinking","assistant_buffer":"part ","can_control":false}
	}`
	var snap protocol.SessionSnapshot
	if err := json.Unmarshal([]byte(payload), &snap); err != nil {
		t.Fatal(err)
	}
	tl := New()
	tl.RestoreSnapshot(&snap)
	tl.RestoreSnapshot(&snap)
	entries := tl.Entries()
	if len(entries) != 7 {
		t.Fatalf("snapshot rows = %d, want 7 including one paired call/result and two buffers", len(entries))
	}
	for i, want := range []Kind{KindUser, KindAssistant, KindTool, KindAssistant, KindTool, KindReasoning, KindAssistant} {
		if e := entries[i]; e.Kind != want || e.Streaming != (i == len(entries)-1) {
			t.Fatalf("snapshot row %d: %+v, want kind %s", i, e, want)
		}
	}
	if entries[2].ToolStatus != ToolFailed || entries[4].ID != "t1" || entries[4].ToolStatus != ToolDone || entries[5].Text != "thinking" {
		t.Fatal("snapshot lost tool or reasoning facts")
	}
	if r := requireStage(t, tl, StageReplying); r.CanControl || !r.StartedAt.IsZero() || !r.StageStartedAt.IsZero() {
		t.Fatalf("snapshot invented permission or a clock: %+v", r)
	}
	pushWire(t, tl, "agent.delta", `{"session_id":"s1","kind":"assistant","content":"two"}`)
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"done"}`)
	tl.RestoreSnapshot(&snap) // Late snapshot must not reactivate this run or its buffer.
	got := tl.Entries()
	if r := requireStage(t, tl, ""); r.State != protocol.AgentRunDone || !r.StartedAt.IsZero() || len(got) != len(entries) {
		t.Fatalf("snapshot replay after completion: run=%+v, rows=%d", r, len(got))
	}
	if e := got[6]; e.ID != entries[6].ID || e.Text != "part two" || e.Streaming {
		t.Fatalf("continued snapshot buffer = %+v", e)
	}
	for _, e := range got {
		if !e.StartedAt.IsZero() || !e.EndedAt.IsZero() || !e.ToolStartedAt.IsZero() || !e.ToolEndedAt.IsZero() {
			t.Fatalf("fabricated duration for snapshot row: %+v", e)
		}
	}
}

func TestV0323AttachDuringToolHasNoStart(t *testing.T) {
	tl := New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "assistant", ToolCalls: []protocol.SnapshotToolCall{{ID: "old", Name: "readfile"}}},
			{Role: "user", Content: "new request"},
			{Role: "assistant", ToolCalls: []protocol.SnapshotToolCall{
				{ID: "saved", Name: "readfile"}, {ID: "t1", Name: "readfile"}, {ID: "t2", Name: "list"},
			}},
			{Role: "tool", ToolCallID: "saved", Content: "saved result"},
		},
		CurrentRun: &protocol.CurrentRunView{RunID: "r1", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseTool},
	})
	requireStage(t, tl, StageTool)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","id":"t1","tool":"readfile","result":"ok"}`)
	requireStage(t, tl, StageTool)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","id":"t2","tool":"list","result":"ok"}`)
	requireStage(t, tl, StageWaitingAfterTool)
	rows := tl.Entries()
	if len(rows) != 5 || rows[0].ToolStatus != ToolUnknown || rows[2].ToolStatus != ToolUnknown {
		t.Fatalf("attach conflated current batch with older calls or saved unknown result: %+v", rows)
	}
	for _, row := range rows[3:] {
		if row.ToolStatus != ToolDone || !row.ToolStartedAt.IsZero() || row.ToolEndedAt.IsZero() {
			t.Fatalf("result after attach did not update in place without inventing a start: %+v", row)
		}
	}
}

func TestTerminalDoesNotInventToolEnd(t *testing.T) {
	tl := New()
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.tool_start", `{"id":"t1","tool":"readfile"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"cancelling"}`)
	requireStage(t, tl, StageCancelling)
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"cancelled"}`)
	requireStage(t, tl, "")
	rows := tl.Entries()
	if len(rows) != 2 || rows[0].ToolStatus != ToolUnknown || rows[0].ToolStartedAt.IsZero() || !rows[0].ToolEndedAt.IsZero() {
		t.Fatalf("run terminal fabricated a tool outcome or duration: %+v", rows)
	}
	if rows[1].Kind != KindTurnDuration {
		t.Fatalf("row after tool = %+v, want the observed turn duration", rows[1])
	}
}

// 切回仍等待 ask/guard 的会话时，快照中的待回复交互要恢复；
// 与实时通知按 id 幂等，重复快照不重建卡片。
func TestSnapshotRestoresPendingInteractions(t *testing.T) {
	run := &protocol.CurrentRunView{
		RunID: "r1", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseGuard,
		WaitingType: protocol.RunWaitingGuard,
		PendingGuards: []protocol.GuardConfirmParams{
			{ID: "g1", ToolCallID: "t1", Tool: "exec", Reason: "确认", CanReply: true},
		},
	}
	tl := New()
	tl.Reset("s1")
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "s1"}, CurrentRun: run})
	if it := tl.Interaction(); it == nil || it.ID != "g1" || it.Kind != protocol.RunWaitingGuard || !it.CanReply {
		t.Fatalf("pending guard not restored: %+v", it)
	}
	// 相同快照重复应用不重建交互；新的实时通知同 ID 只更新回复权。
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "s1"}, CurrentRun: run})
	if it := tl.Interaction(); it == nil || it.ID != "g1" {
		t.Fatalf("duplicate snapshot changed interaction: %+v", it)
	}
	tl.handleGuardConfirm([]byte(`{"id":"g1","session_id":"s1","tool":"exec","reason":"确认","can_reply":false}`))
	if it := tl.Interaction(); it == nil || it.ID != "g1" || it.CanReply {
		t.Fatalf("live notification did not update can_reply: %+v", it)
	}
	if len(tl.Entries()) != 0 {
		t.Fatalf("pending interaction must not add timeline rows: %+v", tl.Entries())
	}
}
