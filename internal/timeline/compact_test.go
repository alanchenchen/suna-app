package timeline

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestCompactTerminalWins(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	push := func(id, state string) {
		tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, protocol.CompactState{
			SessionID: "s1", CompactID: id, State: state,
		}))
	}
	push("c1", "applied")
	first := tl.CompactAppliedAt()
	push("c1", "ready")
	push("c1", "preparing")
	push("c1", "applied")
	if got := tl.Compact(); got == nil || got.State != "applied" || first.IsZero() || tl.CompactAppliedAt() != first {
		t.Fatalf("duplicate/progress changed applied notice: %+v at %v", got, tl.CompactAppliedAt())
	}
	push("c2", "preparing")
	if got := tl.Compact(); got == nil || got.CompactID != "c2" || !tl.CompactAppliedAt().IsZero() {
		t.Fatalf("new compaction retained old applied timestamp: %+v at %v", got, tl.CompactAppliedAt())
	}
}

func TestCompactNoticeIsScopedToSelectedSession(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	applied := protocol.CompactState{SessionID: "s1", CompactID: "c1", State: "applied"}
	push := func(state protocol.CompactState) {
		tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, state))
	}
	push(applied)
	if tl.Compact() == nil || tl.CompactAppliedAt().IsZero() {
		t.Fatal("missing applied notice for current session")
	}
	tl.Reset("s2")
	push(applied) // 切换后仍可能收到上一个会话已发出的通知。
	push(protocol.CompactState{SessionID: "s2", State: "applied"})
	push(protocol.CompactState{SessionID: "s2", CompactID: "c2", State: "unknown"})
	if got := tl.Compact(); got != nil || !tl.CompactAppliedAt().IsZero() {
		t.Fatalf("reset/invalid notifications left notice %+v at %v", got, tl.CompactAppliedAt())
	}
	push(protocol.CompactState{SessionID: "s2", CompactID: "c2", State: "preparing"})
	if got := tl.Compact(); got == nil || got.State != "preparing" {
		t.Fatalf("new session did not receive its notice: %+v", got)
	}
}

func TestCompactSnapshotDoesNotReplayAppliedOrOverwritePush(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	state := protocol.CompactState{SessionID: "s1", CompactID: "c1", State: "applied"}
	snapshot := &protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "s1"}, Compact: &state}
	tl.RestoreSnapshot(snapshot)
	if got := tl.Compact(); got != nil || !tl.CompactAppliedAt().IsZero() {
		t.Fatalf("snapshot replayed old applied outcome: %+v", got)
	}
	state.CompactID = "c2"
	state.State = "preparing"
	tl.RestoreSnapshot(snapshot)
	if got := tl.Compact(); got == nil || got.State != "preparing" {
		t.Fatalf("snapshot did not restore in-flight compact: %+v", got)
	}
	tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, protocol.CompactState{
		SessionID: "s1", CompactID: "c2", State: "applied",
	}))
	tl.RestoreSnapshot(snapshot)
	if got := tl.Compact(); got == nil || got.State != "applied" || tl.CompactAppliedAt().IsZero() {
		t.Fatalf("snapshot overrode newer notification: %+v", got)
	}
}

func TestCompactAppliedKeepsHistoryAndIgnoresOldIDs(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "s1"}, Messages: []protocol.SnapshotMessage{{Role: "user", Content: "keep"}}})
	push := func(s protocol.CompactState) { tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, s)) }
	push(protocol.CompactState{SessionID: "s1", CompactID: "one", State: "ready", Result: &protocol.CompactResult{AfterTokens: 1}})
	if tl.LatestUsage().ContextTokens != 0 || len(tl.Entries()) != 1 {
		t.Fatal("ready changed history or usage")
	}
	push(protocol.CompactState{SessionID: "s1", CompactID: "one", Kind: protocol.CompactKindMixed, State: "applied", Result: &protocol.CompactResult{BeforeTokens: 200, AfterTokens: 100, ContextWindow: 1000}})
	entries := tl.Entries()
	if len(entries) != 2 || entries[0].Text != "keep" || entries[1].Kind != KindCompact || entries[1].Compact.Kind != protocol.CompactKindMixed || tl.LatestUsage().ContextTokens != 100 {
		t.Fatalf("bad applied: entries=%+v usage=%+v", entries, tl.LatestUsage())
	}
	push(protocol.CompactState{SessionID: "s1", CompactID: "two", State: "preparing"})
	push(protocol.CompactState{SessionID: "s1", CompactID: "one", State: "applied", Result: &protocol.CompactResult{AfterTokens: 5}})
	if len(tl.Entries()) != 2 || tl.LatestUsage().ContextTokens != 100 || tl.Compact().CompactID != "two" {
		t.Fatal("stale applied altered state")
	}
}

// 手动压缩的未采用/失败/取消必须留一行，否则界面只会看到菜单重新可点。
func TestCompactManualTerminalLeavesRow(t *testing.T) {
	tests := []struct{ name, state, reason string }{
		{"no source", "skipped", "no_source"},
		{"no gain", "skipped", "no_gain"},
		{"failed", "failed", ""},
		{"cancelled", "cancelled", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := New()
			tl.Reset("s1")
			tl.ExpectManualCompact("m1")
			tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, protocol.CompactState{
				SessionID: "s1", CompactID: "m1", State: tt.state, Reason: tt.reason, Wait: "manual",
			}))
			entries := tl.Entries()
			if len(entries) != 1 || entries[0].Kind != KindCompact || entries[0].Compact.State != tt.state {
				t.Fatalf("entries = %+v, want one %s compact row", entries, tt.state)
			}
		})
	}
}

// 后台压缩的终态不插行：用户没发起，不应在聊天里多一行。
func TestCompactBackgroundTerminalNoRow(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, protocol.CompactState{
		SessionID: "s1", CompactID: "b1", State: "skipped", Reason: "no_gain",
	}))
	if entries := tl.Entries(); len(entries) != 0 {
		t.Fatalf("background terminal inserted %+v", entries)
	}
}

func TestCompactSnapshotTerminalNotReplayed(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	state := protocol.CompactState{SessionID: "s1", CompactID: "old", State: "applied", Result: &protocol.CompactResult{AfterTokens: 10}}
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "s1"}, Compact: &state})
	tl.HandleNotification(notify(t, protocol.NotifySessionCompactState, state))
	if len(tl.Entries()) != 0 || tl.Compact() != nil || tl.LatestUsage().ContextTokens != 0 {
		t.Fatal("snapshot terminal was replayed")
	}
}
