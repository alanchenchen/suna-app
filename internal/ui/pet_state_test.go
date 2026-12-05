package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

// 空草稿必须显示空闲，不能沿用上一个会话的运行状态。
//
// 用户实际遇到的场景：某个会话在跑，切到空会话，大宠物仍然显示「运行中」。
func TestPetIdleInStagedChat(t *testing.T) {
	run := &timeline.Run{ID: "run-1", State: protocol.AgentRunRunning}
	if state, _ := petStateFor(true, PetIdle, "", run); state != PetIdle {
		t.Fatalf("staged chat pet state = %v, want idle", state)
	}
	// 对照：非草稿时同一份 run 确实显示运行中。
	if state, _ := petStateFor(false, PetIdle, "", run); state != PetWorking {
		t.Fatalf("attached chat pet state = %v, want working", state)
	}
}

// 庆祝期间不能被覆盖回空闲，否则弹跳永远看不到。
func TestPetCelebrationSurvivesSync(t *testing.T) {
	run := &timeline.Run{ID: "run-1", State: protocol.AgentRunDone}
	state, celebrated := petStateFor(false, PetIdle, "", run)
	if state != PetHappy {
		t.Fatalf("state = %v after done, want happy", state)
	}
	for i := 0; i < 5; i++ {
		state, celebrated = petStateFor(false, state, celebrated, run)
		if state != PetHappy {
			t.Fatalf("celebration was cut short at frame %d", i)
		}
	}
	// 新 run 可以再次庆祝。
	if state, _ := petStateFor(false, PetIdle, celebrated, &timeline.Run{ID: "run-2", State: protocol.AgentRunDone}); state != PetHappy {
		t.Fatal("a new run did not celebrate")
	}
}

// 思考与运行都能从 run 状态映射出来。
func TestPetStateFromRun(t *testing.T) {
	for _, tc := range []struct {
		name  string
		run   *timeline.Run
		state PetState
	}{
		{"nil run", nil, PetIdle},
		{"running", &timeline.Run{State: protocol.AgentRunRunning}, PetWorking},
		{"reasoning", &timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageReasoning}, PetThinking},
		{"waiting model", &timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageWaitingModel}, PetThinking},
		{"cancelled", &timeline.Run{State: protocol.AgentRunCancelled}, PetIdle},
		{"failed", &timeline.Run{State: protocol.AgentRunFailed}, PetIdle},
	} {
		if state, _ := petStateFor(false, PetIdle, "", tc.run); state != tc.state {
			t.Errorf("%s: state = %v, want %v", tc.name, state, tc.state)
		}
	}
}
