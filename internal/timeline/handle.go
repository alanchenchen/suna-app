package timeline

import (
	"encoding/json"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// HandleNotification 消费一条 notification，返回是否已处理。
//
// 未识别的 method 返回 false，由上层继续分发（例如 session.* 交给 session 包）。
func (t *Timeline) HandleNotification(notification protocol.Notification) bool {
	switch notification.Method {
	case protocol.NotifyAgentDelta:
		t.handleDelta(notification.Params)
	case protocol.NotifyAgentRun:
		t.handleRun(notification.Params)
	case protocol.NotifyAgentUsage:
		t.handleUsage(notification.Params)
	case protocol.NotifyAgentToolStart:
		t.handleToolStart(notification.Params)
	case protocol.NotifyAgentToolGuard:
		t.handleToolGuard(notification.Params)
	case protocol.NotifyAgentToolEnd:
		t.handleToolEnd(notification.Params)
	case protocol.NotifyAgentAskUser:
		t.handleAskUser(notification.Params)
	case protocol.NotifyAgentGuardConfirm:
		t.handleGuardConfirm(notification.Params)
	case protocol.NotifyAgentInteractionResolved:
		t.handleInteractionResolved(notification.Params)
	case protocol.NotifySessionUserMessage:
		t.handleUserMessage(notification.Params)
	case protocol.NotifySessionCompactState:
		t.handleCompactState(notification.Params)
	case protocol.NotifyAgentSteering:
		t.handleSteering(notification.Params)
	case protocol.NotifySkillLoad:
		t.handleSkillLoad(notification.Params)
	default:
		return false
	}
	return true
}

// handleUsage 更新用量统计。
func (t *Timeline) handleUsage(data []byte) {
	var params protocol.UsageParams
	if decode(data, &params) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(params.SessionID) {
		return
	}
	// 同一 run 的后续请求累加到本轮：输出与时长直接相加，
	// 缓存与输入相加后再算比率，等价于按输入加权。
	// 必须在覆盖前取出上一份：覆盖后拿到的就是新值。
	//
	// 用当前 run 的 ID 判断归属：优先用事件自带的 run_id，缺失时才退回本地
	// 当前 run；旧 run 的迟到 usage 不能累加到新一轮。
	runID := params.RunID
	if runID == "" && t.run != nil {
		runID = t.run.ID
	} else if runID != "" && t.run != nil && t.run.ID != "" && runID != t.run.ID {
		return
	}
	retried := false
	if t.run != nil {
		retried = t.run.Retried
	}
	contextTokens := params.EstimatedContextTokens
	if contextTokens <= 0 {
		contextTokens = params.ContextTokens
	}
	prev := t.usage
	usage := Usage{
		ContextTokens:    contextTokens,
		ContextWindow:    params.ContextWindow,
		TurnRunID:        runID,
		TurnInputTokens:  params.InputTokens,
		TurnOutputTokens: params.OutputTokens,
		TurnDurationMs:   int64Value(params.DurationMs),
		TurnFirstTokenMs: int64Value(params.FirstTokenMs),
		TurnRequests:     1,
		TurnRetried:      retried,
	}
	if params.FirstTokenMs != nil {
		usage.TurnFirstTokenSamples = 1
	}
	// decode 段只在首末 token 都存在、末晚于首、输出至少 2 时成立；
	// 窗口过短是网关攒批推送或短响应的异常情形，不参与速度；
	// 输出 token 仍计入本轮展示。
	if params.FirstTokenMs != nil && params.LastTokenMs != nil && params.OutputTokens >= 2 {
		first, last := *params.FirstTokenMs, *params.LastTokenMs
		if last-first >= minSpeedDecodeMs {
			usage.TurnDecodeMs = last - first
			usage.TurnSpeedOutput = int64(params.OutputTokens - 1)
		}
	}
	// 缺字段当 0 计：Runtime 的 cache_read_tokens 带 omitempty，
	// 未命中时根本不发，不能当成“不可信”而丢掉整轮命中率。
	if params.CacheReadTokens != nil && *params.CacheReadTokens >= 0 && *params.CacheReadTokens <= params.InputTokens {
		usage.TurnCacheRead = *params.CacheReadTokens
	}
	if runID != "" && prev.TurnRunID == runID {
		usage.TurnInputTokens += prev.TurnInputTokens
		usage.TurnOutputTokens += prev.TurnOutputTokens
		usage.TurnDurationMs += prev.TurnDurationMs
		usage.TurnFirstTokenMs += prev.TurnFirstTokenMs
		usage.TurnFirstTokenSamples += prev.TurnFirstTokenSamples
		usage.TurnDecodeMs += prev.TurnDecodeMs
		usage.TurnSpeedOutput += prev.TurnSpeedOutput
		usage.TurnRequests += prev.TurnRequests
		usage.TurnCacheRead += prev.TurnCacheRead
		usage.TurnRetried = usage.TurnRetried || prev.TurnRetried
		usage.TurnElapsedMs = prev.TurnElapsedMs
	}
	t.usage = usage
	t.markDirty()
}

func int64Value(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}

// handleAskUser 记录挂起中的 AskUser 交互。
func (t *Timeline) handleAskUser(data []byte) {
	var params protocol.AskUserParams
	if decode(data, &params) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.acceptInteraction(params.SessionID, params.ID) {
		return
	}
	now := time.Now()
	t.finishStreaming(now)
	// 等回答不是工具在执行：不停掉计时的话，工具行会一直算下去，
	// 看起来像卡住了。
	t.suspendActiveTools()
	t.setStage(StageAsk, now)
	t.setInteraction(&Interaction{
		ID:          params.ID,
		Kind:        protocol.RunWaitingAsk,
		CanReply:    params.CanReply,
		Question:    params.Question,
		Options:     params.Options,
		AllowCustom: params.AllowCustom,
	})
}

// handleGuardConfirm 记录挂起中的 Guard 确认。
func (t *Timeline) handleGuardConfirm(data []byte) {
	var params protocol.GuardConfirmParams
	if decode(data, &params) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.acceptInteraction(params.SessionID, params.ID) {
		return
	}
	now := time.Now()
	t.finishStreaming(now)
	// 等确认不是工具在执行：不停掉计时的话，工具行会一直算下去。
	t.suspendActiveTools()
	t.setStage(StageGuard, now)
	t.setInteraction(&Interaction{
		ID:            params.ID,
		Kind:          protocol.RunWaitingGuard,
		CanReply:      params.CanReply,
		Tool:          params.Tool,
		ToolCallID:    params.ToolCallID,
		ToolParams:    params.Params,
		ReadOnly:      params.ReadOnly,
		Reason:        params.Reason,
		ReviewCode:    params.ReviewCode,
		ReviewMessage: params.ReviewMessage,
	})
	if entry := t.entry(params.ToolCallID); entry != nil && entry.Kind == KindTool && entry.ToolStatus == ToolRunning {
		t.updateEntry(entry, func(e *Entry) { e.ToolStatus = ToolGuard })
	}
}

func (t *Timeline) setInteraction(next *Interaction) {
	// 同 ID 的重发可能更新回复权；保留已观察到的工具结果事实。
	if prev := t.interaction; prev != nil && prev.ID == next.ID {
		next.toolEnded = prev.toolEnded
	}
	t.interaction = next
	t.markDirty()
}

func (t *Timeline) acceptInteraction(sessionID, id string) bool {
	return id != "" && t.matchesSession(sessionID) &&
		(t.run == nil || (t.run.Active() && t.run.State != protocol.AgentRunCancelling))
}

// handleInteractionResolved 关闭已解决的交互。
//
// 幂等：其它客户端回复、交互过期或重连后都可能收到该通知，必须无条件关闭。
func (t *Timeline) handleInteractionResolved(data []byte) {
	var params protocol.InteractionResolvedParams
	if decode(data, &params) != nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(params.SessionID) || t.interaction == nil || t.interaction.ID != params.ID {
		return
	}
	// resolved 只结束交互。回到已观察到的工具阶段，不猜测决策或开始下一次模型请求。
	if t.run != nil && (t.run.Stage == StageGuard || t.run.Stage == StageAsk) {
		var stage Stage
		if len(t.activeTools) > 0 {
			stage = StageTool
		} else if t.interaction.toolEnded {
			stage = StageWaitingAfterTool
		}
		t.setStage(stage, time.Now())
	}
	t.interaction = nil
	t.markDirty()
}

// handleUserMessage 追加一条用户消息。
//
// 直接发送时本连接不会收到该通知（发送方本地渲染）；steering applied 时
// 所有 attached 客户端都会收到。
func (t *Timeline) handleUserMessage(data []byte) {
	var params protocol.UserMessageParams
	if decode(data, &params) != nil {
		return
	}
	entry := liveUserEntry(params.Parts)
	if entry.Text == "" && !hasImagePart(entry.UserParts) {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(params.SessionID) {
		return
	}
	id := params.MessageID
	if id == "" {
		id = params.ClientMsgID
	}
	if id == "" {
		id = generateID()
	}
	if t.entry(id) != nil {
		return
	}
	t.finishStreaming(time.Now())
	if t.run != nil && (t.run.Stage == StageReplying || t.run.Stage == StageReasoning) {
		t.setStage("", time.Now())
	}
	entry.ID = id
	t.append(entry)
}

// handleSteering 按 id 幂等合并运行中消息状态。
func (t *Timeline) handleSteering(data []byte) {
	var params protocol.SteeringMessage
	if decode(data, &params) != nil {
		return
	}
	// steering 不进入主时间线：只有 applied 之后才通过 session.user_message 出现。
	// 队列单独维护，供 UI 显示“已排队”与撤回入口。
	t.applySteering(params)
}

// joinParts 只用于待应用的 steering 摘要；正式用户消息保留有序结构。
func joinParts(parts []protocol.MessagePart) string {
	if len(parts) == 0 {
		return ""
	}
	out := ""
	for _, part := range parts {
		if part.Type == "text" {
			out += part.Text
			continue
		}
		if part.Source.Name != "" {
			out += "[" + part.Source.Name + "]"
		}
	}
	return out
}

func decode(data []byte, out any) error {
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, out)
}

// idSeq 为无 ID 的条目提供进程内唯一 ID。
var idSeq atomic.Uint64

func generateID() string {
	return fmt.Sprintf("local-%d", idSeq.Add(1))
}
