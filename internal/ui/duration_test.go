package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

// Runtime 的消息不存时间戳（internal/memory/history.go 无 CreatedAt），
// 因此快照恢复的历史条目不得显示耗时，也不能用恢复时刻伪造。
func TestSnapshotHistoryHasNoDuration(t *testing.T) {
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: "问题", Kind: protocol.SnapshotKindText},
			{Role: "assistant", Content: "回答", Kind: protocol.SnapshotKindText},
		},
	})

	for _, entry := range tl.Entries() {
		if !entry.StartedAt.IsZero() {
			t.Fatalf("entry %q StartedAt = %v, want zero for snapshot history",
				entry.ID, entry.StartedAt)
		}
		if got := roundDuration(locales.In("en"), entry.StartedAt, entry.EndedAt, false); got != "" {
			t.Fatalf("entry %q duration = %q, want empty", entry.ID, got)
		}
	}
}

// 快照里的 current_run 流式缓冲同样不设起始时间：
// 后续 delta 到达时才重新开始计时。
func TestSnapshotCurrentRunHasNoStart(t *testing.T) {
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		CurrentRun: &protocol.CurrentRunView{
			RunID:           "r1",
			State:           protocol.AgentRunRunning,
			AssistantBuffer: "半句话",
		},
	})

	for _, entry := range tl.Entries() {
		if !entry.StartedAt.IsZero() {
			t.Fatalf("entry %q StartedAt = %v, want zero", entry.ID, entry.StartedAt)
		}
	}
}

// 实时流必须计时：首个 delta 记录起点，run 终态记录终点。
func TestLiveStreamDuration(t *testing.T) {
	tl := timeline.New()
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentDelta,
		Params: []byte(`{"run_id":"r1","kind":"assistant","content":"回答"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentRun,
		Params: []byte(`{"run_id":"r1","state":"done"}`),
	})

	entries := tl.Entries()
	if len(entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(entries))
	}
	entry := entries[0]
	if entry.StartedAt.IsZero() {
		t.Fatal("StartedAt is zero, want set on first delta")
	}
	if entry.EndedAt.IsZero() {
		t.Fatal("EndedAt is zero, want set when run finishes")
	}
	if entry.EndedAt.Before(entry.StartedAt) {
		t.Fatal("EndedAt is before StartedAt")
	}
}

// 工具行同样只在实时事件里计时；快照工具不带时间。
func TestSnapshotToolHasNoDuration(t *testing.T) {
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "assistant", Kind: protocol.SnapshotKindText, ToolCalls: []protocol.SnapshotToolCall{
				{ID: "t1", Name: "exec"},
			}},
		},
	})

	for _, entry := range tl.Entries() {
		if entry.Kind != timeline.KindTool {
			continue
		}
		if !entry.ToolStartedAt.IsZero() || !entry.ToolEndedAt.IsZero() {
			t.Fatalf("tool %q has timestamps, want none from snapshot", entry.ID)
		}
	}
}

// 运行中的工具显示已耗时，完成后显示总耗时。
func TestToolDurationStates(t *testing.T) {
	start := time.Now().Add(-3 * time.Second)

	running := roundDuration(locales.In("en"), start, time.Time{}, true)
	if running == "" {
		t.Fatal("running duration is empty")
	}

	done := roundDuration(locales.In("en"), start, time.Now(), false)
	if done == "" {
		t.Fatal("done duration is empty")
	}
}
