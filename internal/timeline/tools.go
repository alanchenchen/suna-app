package timeline

import (
	"encoding/json"
	"strings"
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
	if !t.matchesSession(p.SessionID) || t.staleRun(p.RunID) {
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
		e.Intent = safeIntent(p.Intent)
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
	var p protocol.ToolGuardParams
	if decode(data, &p) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) || t.staleRun(p.RunID) {
		return
	}
	e := t.entry(p.ToolCallID)
	if e == nil || e.Kind != KindTool || !e.ToolEndedAt.IsZero() {
		return
	}
	// confirm 只表示需要确认。真正挂起必须等独立的 guard_confirm 通知。
	if p.Decision == "reject" && (e.ToolStatus == ToolRunning || e.ToolStatus == ToolGuard || e.ToolStatus == ToolUnknown) {
		reason := safeGuardReason(p.Reason)
		t.updateEntry(e, func(e *Entry) {
			e.ToolStatus = ToolRejected
			e.GuardReason = reason
		})
	}
}

func (t *Timeline) handleToolEnd(data []byte) {
	// 不解码工具的输出正文；聊天只消费执行状态和结构化元数据。
	// 例外是 askuser：它的“输出”就是用户自己的回答，展开时该看得到。
	var p struct {
		SessionID string `json:"session_id"`
		RunID     string `json:"run_id"`
		ID        string `json:"id"`
		Tool      string `json:"tool"`
		Result    string `json:"result"`
		Error     bool   `json:"error"`
		// nil 表示未进入执行段（如 Guard 拒绝）；0ms 是有效值。
		DurationMs *int64         `json:"duration_ms"`
		Metadata   map[string]any `json:"metadata"`
	}
	if decode(data, &p) != nil || p.ID == "" {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) || t.staleRun(p.RunID) {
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
		// 只对 askuser 读正文：它是用户自己的回答，展开时该看得到。
		if e.Tool == askUserTool && !p.Error {
			e.AskAnswer = askAnswerText(p.Result)
		}
		e.ToolEndedAt = now
		// Runtime 的执行段耗时不含审批等待；字段缺省表示未执行，不回退本地计时。
		if p.DurationMs != nil {
			e.ToolDurationMs, e.ToolDurationSet = *p.DurationMs, true
		}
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

// suspendActiveTools 把正在跑的工具标为“等用户”，不再计时。
//
// 等确认或回答时，工具已经跑到一半、正在等人，不是还在执行。
// 不改状态的话工具行会一直累加耗时，看起来像卡死。
//
// 不从 activeTools 里移除：工具确实还没结束，tool_end 仍要能
// 把它算进“最后一个结束的工具”，否则 stage 会跳过 StageTool。
func (t *Timeline) suspendActiveTools() {
	for id := range t.activeTools {
		if e := t.entry(id); e != nil && e.Kind == KindTool && e.ToolStatus == ToolRunning {
			t.updateEntry(e, func(next *Entry) { next.ToolStatus = ToolGuard })
		}
	}
}

// askUserTool 是 Runtime 的提问工具名。
const askUserTool = "askuser"

// askAnswerText 从 askuser 的工具结果里取出回答。
//
// Runtime 返回 {"answer":"..."}；解析失败时原样返回，
// 不因为格式意外就把用户看到的内容丢掉。
func askAnswerText(result string) string {
	result = strings.TrimSpace(result)
	if result == "" {
		return ""
	}
	var payload struct {
		Answer string `json:"answer"`
	}
	if json.Unmarshal([]byte(result), &payload) == nil && payload.Answer != "" {
		return payload.Answer
	}
	return result
}
