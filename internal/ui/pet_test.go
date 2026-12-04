package ui

import (
	"testing"
)

// 宠物必须能推进相位并产生眨眼，否则界面上是个静止的方块。
func TestPetAnimates(t *testing.T) {
	pet := NewPet(24)
	if pet.State() != PetIdle {
		t.Fatalf("initial state = %v, want idle", pet.State())
	}

	// 推进到眨眼窗口内，blink 应大于 0。
	pet.Advance(pet.startedAt.Add(4200 * 1000 * 1000 * 0.96))
	if pet.blink <= 0 {
		t.Fatalf("blink = %v at phase %.2f, want > 0 during blink window", pet.blink, pet.phase)
	}

	// 周期开头应完全睁眼。
	pet2 := NewPet(24)
	pet2.Advance(pet2.startedAt.Add(100 * 1000 * 1000))
	if pet2.blink != 0 {
		t.Fatalf("blink = %v at start of cycle, want 0", pet2.blink)
	}
}

// 状态切换必须重置相位，避免动效跳变。
func TestPetStateReset(t *testing.T) {
	pet := NewPet(24)
	pet.Advance(pet.startedAt.Add(2000 * 1000 * 1000))
	before := pet.phase
	if before == 0 {
		t.Fatal("phase did not advance")
	}
	pet.SetState(PetWorking)
	if pet.phase != 0 {
		t.Fatalf("phase = %v after SetState, want 0", pet.phase)
	}
}

// 非空闲状态不眨眼。
func TestPetNoBlinkWhenBusy(t *testing.T) {
	for _, state := range []PetState{PetWorking, PetThinking, PetHappy} {
		pet := NewPet(24)
		pet.SetState(state)
		pet.Advance(pet.startedAt.Add(4200 * 1000 * 1000))
		if pet.blink != 0 {
			t.Fatalf("state %v blink = %v, want 0", state, pet.blink)
		}
	}
}

// 活跃状态必须排帧，否则只有换色、没有动画。
func TestPetActiveStatesAnimate(t *testing.T) {
	for _, state := range []PetState{PetWorking, PetThinking, PetHappy} {
		pet := NewPet(24)
		pet.SetState(state)
		if delay := pet.nextFrame(pet.startedAt); delay <= 0 {
			t.Fatalf("state %v scheduled no frame", state)
		}
	}
}

// 运行中上下浮动，且幅度有界。
func TestPetWorkingBobs(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetWorking)
	period := pet.period()
	pet.Advance(pet.startedAt.Add(period / 4))
	up := pet.bob()
	pet.Advance(pet.startedAt.Add(period * 3 / 4))
	down := pet.bob()
	if !(up > 0 && down < 0) {
		t.Fatalf("bob = %v then %v, want positive then negative", up, down)
	}
	if max(up, -down) > 100*0.05 {
		t.Fatalf("bob amplitude %v exceeds 5%% of size", max(up, -down))
	}
}

// 思考时两眼交替错位，且幅度有界。
func TestPetThinkingEyesAlternate(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetThinking)
	pet.Advance(pet.startedAt.Add(pet.period() / 4))
	left, right := pet.eyeOffset(0), pet.eyeOffset(1)
	if left == right {
		t.Fatalf("eyes offset equally (%v), want alternating", left)
	}
	if left == 0 {
		t.Fatal("eyes did not move")
	}
	for _, off := range []float32{left, right} {
		if off < -100*0.04 || off > 100*0.04 {
			t.Fatalf("eye offset %v exceeds 4%% of size", off)
		}
	}
}

// 完成态弹跳一次后回到原位。
func TestPetHappyBouncesOnce(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetHappy)
	pet.Advance(pet.startedAt.Add(pet.period() / 4))
	if pet.bob() <= 0 {
		t.Fatalf("bob = %v during first half, want positive", pet.bob())
	}
	pet.Advance(pet.startedAt.Add(pet.period() * 3 / 4))
	if pet.bob() != 0 {
		t.Fatalf("bob = %v after first half, want 0", pet.bob())
	}
}

// 空闲不位移，也不错位眼睛。
func TestPetIdleStaysStill(t *testing.T) {
	pet := NewPet(100)
	pet.Advance(pet.startedAt.Add(pet.period() / 4))
	if pet.bob() != 0 || pet.eyeOffset(0) != 0 || pet.eyeOffset(1) != 0 {
		t.Fatalf("idle moved: bob=%v offsets=%v/%v", pet.bob(), pet.eyeOffset(0), pet.eyeOffset(1))
	}
}

// 发送按钮的强调程度必须随草稿平滑过渡，而不是瞬间跳变。
func TestComposerSendTransition(t *testing.T) {
	c := NewComposer()
	if c.sendT != 0 {
		t.Fatalf("initial sendT = %v, want 0", c.sendT)
	}

	c.draft = "你好"
	c.advance()
	if c.sendT <= 0 || c.sendT >= 1 {
		t.Fatalf("sendT = %v after one step, want between 0 and 1", c.sendT)
	}

	// 多次推进后到达 1。
	for i := 0; i < 10; i++ {
		c.advance()
	}
	if c.sendT != 1 {
		t.Fatalf("sendT = %v after settling, want 1", c.sendT)
	}

	// 清空后回落。
	c.draft = ""
	for i := 0; i < 10; i++ {
		c.advance()
	}
	if c.sendT != 0 {
		t.Fatalf("sendT = %v after clearing, want 0", c.sendT)
	}
}

// 空草稿提交必须是 no-op，不能发出空消息。
func TestComposerIgnoresEmptySubmit(t *testing.T) {
	c := NewComposer()
	called := false
	c.submitRun(nil, func(string) { called = true }, nil)
	if called {
		t.Fatal("onSubmit called for empty draft")
	}
}

// Submission keeps the draft until the asynchronous send is accepted.
func TestComposerRetainsDraftAfterSubmit(t *testing.T) {
	c := NewComposer()
	c.draft = "你好"
	var got string
	c.submitRun(nil, func(text string) { got = text }, nil)
	if got != "你好" {
		t.Fatalf("onSubmit got %q, want 你好", got)
	}
	if c.draft != "你好" {
		t.Fatalf("draft = %q after submit, want retained text", c.draft)
	}
}

// 颜色混合必须落在两端之间，且端点精确。
func TestBlend(t *testing.T) {
	a := hex("#000000")
	b := hex("#FFFFFF")

	if got := blend(a, b, 0); got != a {
		t.Fatalf("blend(t=0) = %v, want %v", got, a)
	}
	if got := blend(a, b, 1); got != b {
		t.Fatalf("blend(t=1) = %v, want %v", got, b)
	}
	mid := blend(a, b, 0.5)
	if mid.R < 0x70 || mid.R > 0x90 {
		t.Fatalf("blend(t=0.5).R = %#x, want ~0x80", mid.R)
	}
}
