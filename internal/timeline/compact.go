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
	// wait=manual 只由手动请求产生，比 RPC 应答更早到达，用它登记不会与终态竞争。
	if params.Wait == "manual" {
		t.manualCompactID = params.CompactID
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
	} else if params.CompactID == t.manualCompactID {
		// 手动压缩的未采用/失败/取消必须留一行：否则菜单恢复可点，用户
		// 无法区分“压缩完了”“没东西可压”和“失败了”。
		t.append(&Entry{Kind: KindCompact, Compact: &params})
	}
	if isCompactTerminal(params.State) && params.CompactID == t.manualCompactID {
		t.manualCompactID = ""
	}
	t.setCompact(&params, appliedAt)
	t.markDirty()
}

// ExpectManualCompact 登记一次手动压缩的 compact_id。
//
// 终态会清空 Wait，无法事后区分手动与后台；只有发起方知道这是手动请求。
// 通知可能先于 RPC 应答到达并已进入终态，此时不再登记已结束的 ID。
func (t *Timeline) ExpectManualCompact(id string) {
	if id == "" {
		return
	}
	t.mu.Lock()
	if !t.compactSeen[id] {
		t.manualCompactID = id
	}
	t.mu.Unlock()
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
