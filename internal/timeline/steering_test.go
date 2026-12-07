package timeline

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// steeringNotify 构造一条 steering 通知。
func steeringNotify(t *testing.T, params protocol.SteeringMessage) protocol.Notification {
	t.Helper()
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Notification{Method: protocol.NotifyAgentSteering, Params: data}
}

// 排队的运行中消息必须进入队列，且不混入主时间线。
func TestSteeringQueued(t *testing.T) {
	tl := New()
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringQueued,
		Parts: []protocol.MessagePart{{Type: "text", Text: "补充一句"}},
	}))

	queue := tl.Steering()
	if len(queue) != 1 {
		t.Fatalf("Steering() = %d, want 1", len(queue))
	}
	if queue[0].Text != "补充一句" {
		t.Fatalf("Text = %q, want 补充一句", queue[0].Text)
	}
	if !queue[0].Pending() {
		t.Fatal("Pending() = false, want true for queued")
	}
	// 主时间线不应出现该消息。
	if entries := tl.Entries(); len(entries) != 0 {
		t.Fatalf("Entries() = %d, want 0 before applied", len(entries))
	}
}

// 重复的 queued 通知必须幂等合并，不重复插入。
func TestSteeringQueuedIdempotent(t *testing.T) {
	tl := New()
	params := protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringQueued,
		Parts: []protocol.MessagePart{{Type: "text", Text: "补充"}},
	}
	for i := 0; i < 3; i++ {
		tl.HandleNotification(steeringNotify(t, params))
	}
	if got := len(tl.Steering()); got != 1 {
		t.Fatalf("Steering() = %d, want 1 after duplicate queued", got)
	}
}

// applied 后必须从队列移除：正文会通过 session.user_message 进入主时间线。
func TestSteeringAppliedRemoves(t *testing.T) {
	tl := New()
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringQueued,
		Parts: []protocol.MessagePart{{Type: "text", Text: "补充"}},
	}))
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringApplied,
	}))
	if got := len(tl.Steering()); got != 0 {
		t.Fatalf("Steering() = %d, want 0 after applied", got)
	}
}

// removed 与 rejected 同样清理队列，避免残留。
func TestSteeringTerminalStates(t *testing.T) {
	for _, state := range []protocol.SteeringState{
		protocol.SteeringRemoved, protocol.SteeringRejected,
	} {
		t.Run(string(state), func(t *testing.T) {
			tl := New()
			tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
				ID: "s1", RunID: "r1", State: protocol.SteeringQueued, CanControl: true,
				Parts: []protocol.MessagePart{{Type: "text", Text: "补充"}},
			}))
			tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
				ID: "s1", RunID: "r1", State: state, CanControl: true,
			}))
			if got := len(tl.Steering()); got != 0 {
				t.Fatalf("Steering() = %d, want 0 after %s", got, state)
			}
			// 未进入 run 的消息必须退回草稿，按提交顺序。
			if got := tl.TakeReturnedSteering(); len(got) != 1 || got[0] != "补充" {
				t.Fatalf("TakeReturnedSteering() = %q, want [补充]", got)
			}
			if got := tl.TakeReturnedSteering(); len(got) != 0 {
				t.Fatalf("second TakeReturnedSteering() = %q, want empty", got)
			}
		})
	}
}

// applied 已进入主时间线，不能再退回草稿；没有控制权的观察者也不退回。
func TestSteeringAppliedDoesNotReturnDraft(t *testing.T) {
	tl := New()
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringQueued, CanControl: true,
		Parts: []protocol.MessagePart{{Type: "text", Text: "补充"}},
	}))
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringApplied, CanControl: true,
	}))
	if got := tl.TakeReturnedSteering(); len(got) != 0 {
		t.Fatalf("applied returned draft %q, want none", got)
	}

	observer := New()
	observer.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s2", RunID: "r1", State: protocol.SteeringQueued, CanControl: false,
		Parts: []protocol.MessagePart{{Type: "text", Text: "别人的"}},
	}))
	observer.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s2", RunID: "r1", State: protocol.SteeringRejected, CanControl: false,
	}))
	if got := observer.TakeReturnedSteering(); len(got) != 0 {
		t.Fatalf("observer returned draft %q, want none", got)
	}
}

// 只有运行中、有控制权、无挂起交互时才允许插话。
func TestCanSteer(t *testing.T) {
	tests := []struct {
		name string
		run  *Run
		want bool
	}{
		{name: "no run", run: nil, want: false},
		{name: "running with control", run: &Run{State: protocol.AgentRunRunning, CanControl: true}, want: true},
		{name: "running without control", run: &Run{State: protocol.AgentRunRunning, CanControl: false}, want: false},
		{name: "done", run: &Run{State: protocol.AgentRunDone, CanControl: true}, want: false},
		{name: "cancelling", run: &Run{State: protocol.AgentRunCancelling, CanControl: true}, want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tl := New()
			tl.run = tt.run
			if got := tl.CanSteer(); got != tt.want {
				t.Fatalf("CanSteer() = %v, want %v", got, tt.want)
			}
		})
	}
}

// 有挂起的 Guard / AskUser 时不允许插话：输入应留给决策。
func TestCanSteerBlockedByInteraction(t *testing.T) {
	tl := New()
	tl.run = &Run{State: protocol.AgentRunRunning, CanControl: true}
	tl.interaction = &Interaction{ID: "g1", Kind: protocol.RunWaitingGuard}

	if tl.CanSteer() {
		t.Fatal("CanSteer() = true with pending interaction, want false")
	}
}

// 切换会话必须清空 steering 队列。
func TestResetClearsSteering(t *testing.T) {
	tl := New()
	tl.HandleNotification(steeringNotify(t, protocol.SteeringMessage{
		ID: "s1", RunID: "r1", State: protocol.SteeringQueued,
		Parts: []protocol.MessagePart{{Type: "text", Text: "补充"}},
	}))
	tl.Reset("s2")
	if got := len(tl.Steering()); got != 0 {
		t.Fatalf("Steering() = %d after Reset, want 0", got)
	}
}
