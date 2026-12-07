package timeline

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Steering 是一条已提交但尚未应用的运行中消息。
//
// 它在 run 进行中排队，在下一个安全边界并入同一 run。
// 只有 applied 之后才会通过 session.user_message 出现在主时间线，
// 因此这里单独维护，不混入 entries。
type Steering struct {
	// ID 是 Runtime 分配的消息 ID（agent.steering 的 id）。
	ID string
	// ClientMsgID 是客户端幂等 ID，用于把本地乐观条目与通知对上。
	ClientMsgID string
	// RunID 是所属 run。
	RunID string
	// Text 是消息正文。
	Text string
	// State 是当前状态。
	State protocol.SteeringState
	// Sequence 是 Runtime 的排序键。
	Sequence uint64
	// CanControl 表示本连接能否撤回。
	CanControl bool
	// SubmittedAt 是本地提交时间，用于展示等待时长。
	SubmittedAt time.Time
}

// Pending 报告该消息是否仍在等待应用。
func (s *Steering) Pending() bool {
	return s != nil && s.State == protocol.SteeringQueued
}

// Steering 返回当前排队的运行中消息，按提交顺序。
func (t *Timeline) Steering() []*Steering {
	t.mu.RLock()
	out := make([]*Steering, len(t.steering))
	copy(out, t.steering)
	t.mu.RUnlock()
	return out
}

// CanSteer 报告当前是否可以发送运行中消息。
//
// 条件与 TUI 的 canSteerCurrentRun 一致：run 进行中、本连接有控制权、
// 且没有挂起的 Guard / AskUser 交互（此时输入应留给决策）。
func (t *Timeline) CanSteer() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if !t.run.Active() || !t.run.CanControl {
		return false
	}
	return t.interaction == nil
}

// applySteering 按 id 幂等合并一条 steering 通知。
//
// 状态机：queued → applied / removed / rejected。
// applied 后从队列移除：正文会通过 session.user_message 进入主时间线。
func (t *Timeline) applySteering(params protocol.SteeringMessage) {
	t.mu.Lock()
	defer t.mu.Unlock()

	existing := t.steeringByID(params.ID)
	switch params.State {
	case protocol.SteeringQueued:
		text := joinParts(params.Parts)
		if existing != nil {
			// 重复的 queued 只更新状态，不重复插入。
			existing.State = params.State
			existing.Sequence = params.Sequence
			existing.CanControl = params.CanControl
			break
		}
		t.steering = append(t.steering, &Steering{
			ID:          params.ID,
			ClientMsgID: params.ClientMsgID,
			RunID:       params.RunID,
			Text:        text,
			State:       params.State,
			Sequence:    params.Sequence,
			CanControl:  params.CanControl,
			SubmittedAt: time.Now(),
		})
	case protocol.SteeringApplied, protocol.SteeringRemoved, protocol.SteeringRejected:
		// 终态：从队列移除，避免残留。
		returned := t.removeSteering(params.ID)
		// removed / rejected 表示消息没有进入 run：正文退回草稿，让用户改完再发。
		// applied 已经通过 session.user_message 进入主时间线，不能再退回。
		if returned != nil && params.CanControl &&
			(params.State == protocol.SteeringRemoved || params.State == protocol.SteeringRejected) {
			t.returnedSteering = append(t.returnedSteering, returned.Text)
		}
	}
	t.markDirty()
}

// TakeReturnedSteering 取走并清空待退回草稿的 steering 正文，按提交顺序。
//
// 由 UI 在重绘时调用：只有视图知道草稿当前内容，合并规则属于展示层。
func (t *Timeline) TakeReturnedSteering() []string {
	t.mu.Lock()
	out := t.returnedSteering
	t.returnedSteering = nil
	t.mu.Unlock()
	return out
}

// steeringByID 查找一条排队消息；调用方必须已持有写锁。
func (t *Timeline) steeringByID(id string) *Steering {
	for _, item := range t.steering {
		if item.ID == id {
			return item
		}
	}
	return nil
}

// removeSteering 从队列移除一条消息并返回它，未命中返回 nil；调用方必须已持有写锁。
func (t *Timeline) removeSteering(id string) *Steering {
	for i, item := range t.steering {
		if item.ID == id {
			t.steering = append(t.steering[:i], t.steering[i+1:]...)
			return item
		}
	}
	return nil
}

// clearSteering 清空队列；调用方必须已持有写锁。
func (t *Timeline) clearSteering() {
	t.steering = nil
}
