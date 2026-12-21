package timeline

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Stage 是由公开事件驱动的展示阶段；不是 agent.run 的 wire 字段，也不授予控制权。
type Stage string

const (
	StageWaitingModel     Stage = "waiting_model"
	StageReasoning        Stage = "reasoning"
	StageReplying         Stage = "replying"
	StageTool             Stage = "tool"
	StageWaitingAfterTool Stage = "waiting_after_tool"
	StageGuard            Stage = "guard"
	StageAsk              Stage = "ask"
	StageCompact          Stage = "compact"
	StageSkill            Stage = "skill"
	StageRetrying         Stage = "retrying"
	StageCancelling       Stage = "cancelling"
)

func stageForPhase(phase protocol.AgentRunPhase) Stage {
	switch phase {
	case protocol.AgentRunPhaseModel:
		return StageWaitingModel
	case protocol.AgentRunPhaseTool:
		return StageTool
	case protocol.AgentRunPhaseGuard:
		return StageGuard
	case protocol.AgentRunPhaseAsk:
		return StageAsk
	case protocol.AgentRunPhaseCompact:
		return StageCompact
	case protocol.AgentRunPhaseSkill:
		return StageSkill
	}
	return ""
}

func terminal(state protocol.AgentRunState) bool {
	switch state {
	case protocol.AgentRunDone, protocol.AgentRunFailed, protocol.AgentRunCancelled:
		return true
	}
	return false
}

func (t *Timeline) handleRun(data []byte) {
	var p protocol.AgentRunParams
	if decode(data, &p) != nil {
		return
	}
	switch p.State {
	case protocol.AgentRunRunning, protocol.AgentRunRetrying, protocol.AgentRunCancelling,
		protocol.AgentRunDone, protocol.AgentRunFailed, protocol.AgentRunCancelled:
	default:
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) {
		return
	}
	now := time.Now()
	var next Run
	newRun := t.run == nil
	if prev := t.run; prev != nil {
		if p.RunID != "" && prev.ID != "" && p.RunID != prev.ID {
			// 新 run 的首个 lifecycle 一定是 running；旧 run 的迟到终态不能关闭新流。
			if p.State != protocol.AgentRunRunning {
				return
			}
			newRun = true
			t.finishStreaming(now)
			t.finishTools()
			t.interaction = nil
			t.clearSteering()
		} else {
			if (prev.ID != "" && terminal(prev.State)) ||
				(prev.State == protocol.AgentRunCancelling && !terminal(p.State) && p.State != protocol.AgentRunCancelling) {
				return
			}
			next = *prev
		}
	}
	if p.RunID != "" {
		next.ID = p.RunID
	}
	if t.run == nil && t.stream != nil {
		if next.ID != "" && t.stream.runID != "" && next.ID != t.stream.runID {
			if p.State != protocol.AgentRunRunning {
				return
			}
			t.finishStreaming(now)
		} else {
			// 已见到该 run 的输出，不能用后到的模型请求通知当作起点。
			newRun = false
		}
	}
	// 只给新 run 计时；快照接续、重试和后续模型阶段都不能补起点。
	if newRun && p.State == protocol.AgentRunRunning && p.RunID != "" {
		next.StartedAt = now
	}
	next.State = p.State
	if p.Phase != "" {
		next.Phase = p.Phase
	}
	next.CanControl = p.CanControl
	next.ResumeAvailable = p.ResumeAvailable
	next.Error, next.RunError = p.Error, p.RunError
	if p.State != protocol.AgentRunRetrying || p.DelayMs <= 0 {
		next.RetryReceivedAt = time.Time{}
	} else if prev := t.run; newRun || prev == nil || prev.State != protocol.AgentRunRetrying ||
		prev.Attempt != p.Attempt || prev.DelayMs != p.DelayMs || prev.ElapsedMs != p.ElapsedMs || next.RetryReceivedAt.IsZero() {
		// 每次重试从实时通知开始倒计时；同次通知重复到达不能延长等待。
		next.RetryReceivedAt = now
	}
	next.Attempt, next.DelayMs, next.ElapsedMs, next.BudgetMs = p.Attempt, p.DelayMs, p.ElapsedMs, p.BudgetMs
	if p.State == protocol.AgentRunRetrying {
		next.Retried = true
	}
	stage := next.Stage
	switch p.State {
	case protocol.AgentRunDone, protocol.AgentRunFailed, protocol.AgentRunCancelled:
		t.finishStreaming(now)
		t.finishTools()
		t.interaction = nil
		t.clearSteering()
		// 在输出之后追加。Runtime 终态的 duration_ms 是权威值；缺失时用本地观察到的
		// 起点与当前时间。两者都没有时不占造耗时行。
		if prev := t.run; p.RunID != "" && prev != nil && p.RunID == prev.ID {
			var elapsed time.Duration
			known := false
			switch {
			case p.DurationMs != nil:
				elapsed, known = time.Duration(*p.DurationMs)*time.Millisecond, true
			case !prev.StartedAt.IsZero() && !now.Before(prev.StartedAt):
				elapsed, known = now.Sub(prev.StartedAt), true
			}
			// 有起点就留一行：Windows 时钟粗糙，极短的一轮差值会正好为 0。
			if known {
				t.append(&Entry{ID: "turn-duration:" + p.RunID, Kind: KindTurnDuration, TurnDuration: elapsed})
				ms := elapsed.Milliseconds()
				t.usage.TurnElapsedMs = &ms
			}
		}
		stage = ""
	case protocol.AgentRunRetrying:
		t.finishStreaming(now)
		stage = StageRetrying
	case protocol.AgentRunCancelling:
		// cancelling 仍可收到收尾 delta；只收起等待决策，不伪造流的结束。
		t.interaction = nil
		stage = StageCancelling
	case protocol.AgentRunRunning:
		if p.Phase != "" {
			// running/model 是 Runtime 的模型请求边界（包括工具之后的下一步）。
			t.finishStreaming(now)
			stage = stageForPhase(p.Phase)
			if p.Phase == protocol.AgentRunPhaseModel {
				// 下一次模型请求已开始。attach 后可能缺少前一批的部分通知；
				// 清掉旧工具阶段，但不伪造结果与耗时。迟到的结果仍能更新原行。
				t.finishTools()
				t.interaction = nil
			}
		}
	}
	next.moveStage(stage, now)
	t.run = &next
	t.markDirty()
}

func (r *Run) moveStage(stage Stage, now time.Time) {
	if r.Stage != stage {
		r.Stage, r.StageStartedAt = stage, now
		if stage == "" {
			r.StageStartedAt = time.Time{}
		}
	}
}

// setStage 只更新正在运行的展示阶段，不能让消息或工具事件重启 run。
func (t *Timeline) setStage(stage Stage, now time.Time) {
	if t.run == nil || t.run.State != protocol.AgentRunRunning || t.run.Stage == stage {
		return
	}
	next := *t.run
	next.moveStage(stage, now)
	t.run = &next
	t.markDirty()
}

func (t *Timeline) finishTools() {
	for id := range t.activeTools {
		if e := t.entry(id); e != nil && (e.ToolStatus == ToolRunning || e.ToolStatus == ToolGuard) {
			// run 结束并不说明单个工具如何结束；无 tool_end 就没有结果或耗时。
			t.updateEntry(e, func(e *Entry) { e.ToolStatus = ToolUnknown })
		}
	}
	t.activeTools = nil
	t.finishSkillLoads()
}
