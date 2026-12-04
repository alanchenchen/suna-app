package timeline

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// handleCompactState 只更新压缩提示与上下文用量，不改当前聊天记录。
func (t *Timeline) handleCompactState(data []byte) {
	var params protocol.CompactState
	if decode(data, &params) != nil || params.SessionID == "" || params.CompactID == "" {
		return
	}
	if params.State != "preparing" && params.State != "ready" && !isCompactTerminal(params.State) {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if params.SessionID != t.sessionID {
		return
	}
	// 只接受当前候选的后续状态或从未观察过的新候选。老 ID 的迟到事件
	// 不能覆盖新候选、重复插行或回退上下文用量。
	if terminal, seen := t.compactSeen[params.CompactID]; seen &&
		(terminal || t.compact == nil || t.compact.CompactID != params.CompactID) {
		return
	}
	if t.compact != nil && t.compact.CompactID == params.CompactID && t.compact.State == "ready" && params.State == "preparing" {
		return
	}
	var appliedAt time.Time
	if params.State == "applied" {
		appliedAt = time.Now()
		if result := params.Result; result != nil {
			// 与 TUI 一致：只接收已知的上下文统计，不动本轮输入、输出和速度。
			if result.AfterTokens > 0 {
				t.usage.ContextTokens = result.AfterTokens
			}
			if result.ContextWindow > 0 {
				t.usage.ContextWindow = result.ContextWindow
			}
		}
		t.append(&Entry{Kind: KindCompact, Compact: &params})
	}
	t.setCompact(&params, appliedAt)
	t.markDirty()
}

// setCompact 同时更新提示及其时间戳；调用方必须持有写锁。
func (t *Timeline) setCompact(state *protocol.CompactState, appliedAt time.Time) {
	if state != nil && (t.compact == nil || t.compact.CompactID != state.CompactID) {
		t.compactReceivedAt = time.Now()
	}
	t.compact = state
	t.compactAppliedAt = appliedAt
	if state != nil {
		if t.compactSeen == nil {
			t.compactSeen = make(map[string]bool)
		}
		t.compactSeen[state.CompactID] = isCompactTerminal(state.State)
	}
}

func isCompactTerminal(state string) bool {
	switch state {
	case "applied", "skipped", "failed", "cancelled":
		return true
	}
	return false
}
