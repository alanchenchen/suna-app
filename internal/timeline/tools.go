package timeline

import (
	"encoding/json"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func (t *Timeline) handleToolStart(data []byte) {
	var p protocol.ToolStartParams
	if decode(data, &p) != nil || p.ID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) {
		return
	}
	e := t.entry(p.ID)
	if e != nil && (e.Kind != KindTool || !e.ToolStartedAt.IsZero() || !e.ToolEndedAt.IsZero() || e.ToolStatus != ToolUnknown) {
		return
	}
	now := time.Now()
	t.finishStreaming(now)
	parent, _ := parseSubtaskID(p.ID)
	update := func(e *Entry) {
		e.Tool, e.ToolParams = p.Tool, p.Params
		e.ToolStatus, e.ToolStartedAt, e.SubtaskParent = ToolRunning, now, parent
	}
	if e != nil {
		t.updateEntry(e, update)
	} else {
		e = &Entry{ID: p.ID, Kind: KindTool}
		update(e)
		t.append(e)
	}
	if t.run == nil || t.run.Active() {
		if t.activeTools == nil {
			t.activeTools = make(map[string]struct{})
		}
		t.activeTools[p.ID] = struct{}{}
		if t.interaction == nil {
			t.setStage(StageTool, now)
		}
	}
}

func (t *Timeline) handleToolGuard(data []byte) {
	// 公开 wire 字段为 tool_call_id；App 的协议类型目前没有这个字段。
	// TODO: 协议层同步后用 protocol.ToolGuardParams 代替本投影。
	var p struct {
		SessionID  string `json:"session_id"`
		ToolCallID string `json:"tool_call_id"`
		Decision   string `json:"decision"`
	}
	if json.Unmarshal(data, &p) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) {
		return
	}
	e := t.entry(p.ToolCallID)
	if e == nil || e.Kind != KindTool || !e.ToolEndedAt.IsZero() {
		return
	}
	// confirm 只表示需要确认。真正挂起必须等独立的 guard_confirm 通知。
	if p.Decision == "reject" && (e.ToolStatus == ToolRunning || e.ToolStatus == ToolGuard || e.ToolStatus == ToolUnknown) {
		t.updateEntry(e, func(e *Entry) { e.ToolStatus = ToolRejected })
	}
}

func (t *Timeline) handleToolEnd(data []byte) {
	// 不解码工具的输出正文；聊天只消费执行状态和结构化元数据。
	var p struct {
		SessionID string         `json:"session_id"`
		ID        string         `json:"id"`
		Tool      string         `json:"tool"`
		Error     bool           `json:"error"`
		Metadata  map[string]any `json:"metadata"`
	}
	if decode(data, &p) != nil || p.ID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) {
		return
	}
	e := t.entry(p.ID)
	if e != nil && (e.Kind != KindTool || !e.ToolEndedAt.IsZero()) {
		return
	}
	now := time.Now()
	update := func(e *Entry) {
		if e.Tool == "" {
			e.Tool = p.Tool
		}
		if e.Tool == p.Tool {
			e.ToolFeedback = projectToolFeedback(protocol.ToolEndParams{Tool: p.Tool, Error: p.Error, Metadata: p.Metadata})
		}
		e.ToolEndedAt = now
		if e.ToolStatus != ToolRejected {
			if p.Error {
				e.ToolStatus = ToolFailed
			} else {
				e.ToolStatus = ToolDone
			}
		}
	}
	if e != nil {
		// 迟到的结果更新原行，不移动工具、截断正在输出的新行或重置其阶段。
		t.updateEntry(e, update)
	} else {
		// attach 可能只看到结果；在首次观察到的位置展示，不补造开始事件或起点。
		t.finishStreaming(now)
		parent, _ := parseSubtaskID(p.ID)
		e = &Entry{ID: p.ID, Kind: KindTool, SubtaskParent: parent}
		update(e)
		t.append(e)
		if t.run != nil && (t.run.Stage == StageReasoning || t.run.Stage == StageReplying) {
			t.setStage("", now)
		}
	}
	delete(t.activeTools, p.ID)
	if interaction := t.interaction; interaction != nil && !interaction.toolEnded {
		next := *interaction
		next.toolEnded = true
		t.interaction = &next
	}
	if t.run != nil && t.run.Stage == StageTool && len(t.activeTools) == 0 {
		t.setStage(StageWaitingAfterTool, now)
	}
}
