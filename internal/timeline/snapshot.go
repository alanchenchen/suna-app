package timeline

import (
	"encoding/json"
	"strconv"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// RestoreSnapshot 用 Runtime 的权威快照重建时间线。
//
// 重连、切换会话后必须走这里：App 不保留第二份历史，所有内容都来自
// session.attach 的 messages 投影。已压缩工具只展示简洁条目，不制造
// 工具开始/结束事件、计时或子任务运行。
func (t *Timeline) RestoreSnapshot(snapshot *protocol.SessionSnapshot) {
	if snapshot == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	if !t.matchesSession(snapshot.Session.ID) {
		return
	}
	if t.sessionID == "" {
		t.sessionID = snapshot.Session.ID
	}
	for i, message := range snapshot.Messages {
		t.restoreMessage(i, message)
	}
	if snapshot.CurrentRun != nil {
		t.restoreRun(snapshot.CurrentRun, snapshot.Messages)
		// 交互与 steering 独立于 restoreRun：实时 run 已到时快照仍可能带回待回复交互。
		t.restorePendingInteractions(snapshot.CurrentRun.PendingAsks, snapshot.CurrentRun.PendingGuards)
		t.restorePendingSteering(snapshot.CurrentRun.PendingSteering)
	}
	// attach 只恢复在途提示。通知可能先于响应；不能用快照覆盖已经收到的提示。
	if c := snapshot.Compact; t.compact == nil && c != nil && c.CompactID != "" &&
		c.SessionID == t.sessionID {
		if (c.State == "preparing" || c.State == "ready") && !t.compactSeen[c.CompactID] {
			t.setCompact(c, time.Time{})
		} else if isCompactTerminal(c.State) {
			// 快照中的终态不是实时成果；后续重放也不能创建历史行。
			if t.compactSeen == nil {
				t.compactSeen = make(map[string]bool)
			}
			t.compactSeen[c.CompactID] = true
		}
	}
	t.markDirty()
}

// restoreMessage 把一条快照消息转成时间线条目；调用方必须已持有写锁。
func (t *Timeline) restoreMessage(index int, message protocol.SnapshotMessage) {
	switch message.Role {
	case "user":
		t.append(&Entry{
			ID:            snapshotID("user", index, message.ToolCallID),
			Kind:          KindUser,
			Text:          message.Content,
			SnapshotParts: message.Parts,
		})
	case "assistant":
		if message.Content != "" {
			t.append(&Entry{
				ID:   snapshotID("assistant", index, ""),
				Kind: KindAssistant,
				Text: message.Content,
			})
		}
		// 未压缩历史带工具调用声明；已压缩历史只有 observed_tools 标签。
		for j, call := range message.ToolCalls {
			var args map[string]any
			if json.Unmarshal([]byte(call.Arguments), &args) != nil {
				args = nil
			}
			parent, _ := parseSubtaskID(call.ID)
			t.append(&Entry{
				ID:            snapshotID("call:"+strconv.Itoa(index), j, call.ID),
				Kind:          KindTool,
				Tool:          call.Name,
				ToolParams:    args,
				Intent:        safeIntent(call.Intent),
				SubtaskParent: parent,
				// 声明不代表已执行，等有 tool 结果时再覆盖未知状态。
				ToolStatus: ToolUnknown,
			})
		}
		for j, label := range message.ObservedTools {
			t.append(&Entry{
				ID:         snapshotID("observed:"+strconv.Itoa(index), j, ""),
				Kind:       KindTool,
				Tool:       label.Name,
				Intent:     safeIntent(label.Intent),
				ToolStatus: toolStatusFromSnapshot(label.Status),
			})
		}
	case "tool":
		id := snapshotID("result", index, message.ToolCallID)
		e := t.entry(id)
		if e == nil {
			parent, _ := parseSubtaskID(message.ToolCallID)
			e = t.append(&Entry{ID: id, Kind: KindTool, SubtaskParent: parent})
		}
		if e.Kind != KindTool || !e.ToolEndedAt.IsZero() {
			return
		}
		t.updateEntry(e, func(e *Entry) {
			e.ToolStatus = toolStatusFromSnapshot(message.ToolStatus)
		})
	}
}

// toolStatusFromSnapshot 把快照里的 tool_status 映射成工具行状态。
func toolStatusFromSnapshot(status string) ToolStatus {
	switch status {
	case "completed":
		return ToolDone
	case "failed":
		return ToolFailed
	case "cancelled":
		return ToolCancelled
	}
	return ToolUnknown
}

// restoreRun 用快照的 current_run 恢复 run 状态。
//
// 双缓冲没有事件顺序或时间戳；按 TUI 的 reasoning → assistant 顺序恢复，
// 只让最后一个缓冲在 model 阶段继续接收同类 delta，不还原更细的交错或计时。
func (t *Timeline) restoreRun(run *protocol.CurrentRunView, messages []protocol.SnapshotMessage) {
	// 有更新的通知或已应用过同一快照时，不重开放过的行或反转终态。
	if t.run != nil || t.stream != nil {
		return
	}
	r := &Run{ID: run.RunID, State: run.State, Phase: run.Phase, CanControl: run.CanControl}
	// elapsed_ms 是 attach 时刻的权威锚点：用它反推起点，让计时从真实位置继续。
	if run.ElapsedMs > 0 {
		r.StartedAt = time.Now().Add(-time.Duration(run.ElapsedMs) * time.Millisecond)
	}
	model := (run.Phase == "" || run.Phase == protocol.AgentRunPhaseModel) && run.WaitingType == "" &&
		(r.State == protocol.AgentRunRunning || r.State == protocol.AgentRunCancelling)
	switch r.State {
	case protocol.AgentRunRunning:
		switch {
		case run.WaitingType == protocol.RunWaitingGuard:
			r.Stage = StageGuard
		case run.WaitingType == protocol.RunWaitingAsk:
			r.Stage = StageAsk
		case model && run.AssistantBuffer != "":
			r.Stage = StageReplying
		case model && run.ReasoningBuffer != "":
			r.Stage = StageReasoning
		default:
			r.Stage = stageForPhase(run.Phase)
		}
	case protocol.AgentRunRetrying:
		r.Stage = StageRetrying
	case protocol.AgentRunCancelling:
		r.Stage = StageCancelling
	}
	t.run = r
	if r.Stage == StageTool || r.Stage == StageAsk || r.Stage == StageGuard {
		t.restorePendingToolIDs(messages)
	}
	restore := func(kind Kind, text string, streaming bool) {
		if text == "" {
			return
		}
		if streaming {
			t.startStream(run.RunID, kind, text, time.Time{})
		} else {
			t.append(&Entry{Kind: kind, Text: text})
		}
	}
	restore(KindReasoning, run.ReasoningBuffer, model && run.AssistantBuffer == "")
	restore(KindAssistant, run.AssistantBuffer, model)
}

// restorePendingSteering 把快照中的排队消息按 id 幂等放回队列；调用方持有写锁。
func (t *Timeline) restorePendingSteering(items []protocol.SteeringMessage) {
	for _, p := range items {
		if p.ID == "" || p.State != protocol.SteeringQueued || t.steeringByID(p.ID) != nil {
			continue
		}
		t.steering = append(t.steering, &Steering{
			ID: p.ID, ClientMsgID: p.ClientMsgID, RunID: p.RunID, Text: joinParts(p.Parts),
			State: p.State, Sequence: p.Sequence, CanControl: p.CanControl, SubmittedAt: time.Now(),
		})
	}
}

// restorePendingInteractions 把快照中的待回复交互放回当前时间线，
// 与实时通知共用一套接受规则；同 ID 只更新回复权，不重复建卡。
func (t *Timeline) restorePendingInteractions(asks []protocol.AskUserParams, guards []protocol.GuardConfirmParams) {
	for _, p := range asks {
		if p.ID == "" || !t.acceptInteraction(p.SessionID, p.ID) {
			continue
		}
		if current := t.interaction; current != nil && current.ID == p.ID {
			next := *current
			next.CanReply = p.CanReply
			t.setInteraction(&next)
			continue
		}
		t.interaction = &Interaction{ID: p.ID, Kind: protocol.RunWaitingAsk, CanReply: p.CanReply, Question: p.Question, Options: p.Options, AllowCustom: p.AllowCustom}
	}
	for _, p := range guards {
		if p.ID == "" || !t.acceptInteraction(p.SessionID, p.ID) {
			continue
		}
		if current := t.interaction; current != nil && current.ID == p.ID {
			next := *current
			next.CanReply = p.CanReply
			t.setInteraction(&next)
			continue
		}
		t.interaction = &Interaction{ID: p.ID, Kind: protocol.RunWaitingGuard, CanReply: p.CanReply, Tool: p.Tool, ToolCallID: p.ToolCallID, ToolParams: p.Params, ReadOnly: p.ReadOnly, Reason: p.Reason, ReviewCode: p.ReviewCode, ReviewMessage: p.ReviewMessage}
		if entry := t.entry(p.ToolCallID); entry != nil && entry.Kind == KindTool && entry.ToolStatus == ToolRunning {
			t.updateEntry(entry, func(e *Entry) { e.ToolStatus = ToolGuard })
		}
	}
}

// restorePendingToolIDs 跟踪最新工具批次中尚无结果的 ID，只用于阶段判断。
// Runtime 先保存 assistant 的整批调用，再按 ID 保存 tool 结果；不回溯更早的批次，也不补造起点。
func (t *Timeline) restorePendingToolIDs(messages []protocol.SnapshotMessage) {
	var saved map[string]struct{}
	for i := len(messages) - 1; i >= 0; i-- {
		message := messages[i]
		switch message.Role {
		case "tool":
			if saved == nil {
				saved = make(map[string]struct{})
			}
			saved[message.ToolCallID] = struct{}{}
			continue
		case "assistant":
			for _, call := range message.ToolCalls {
				if _, ok := saved[call.ID]; call.ID != "" && !ok {
					if t.activeTools == nil {
						t.activeTools = make(map[string]struct{})
					}
					t.activeTools[call.ID] = struct{}{}
				}
			}
		}
		return
	}
}

// snapshotID 为快照条目生成稳定 ID。
//
// 快照不保证工具调用 ID 可复用（已压缩历史没有），因此按位置生成，
// 保证同一快照重复还原时 ID 一致。
func snapshotID(prefix string, index int, id string) string {
	if id != "" {
		return id
	}
	return prefix + ":" + strconv.Itoa(index)
}
