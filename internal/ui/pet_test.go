package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

// 宠物必须能产生眨眼，否则界面上是个静止的方块。
// 眨眼与状态周期解耦：用独立的 blinkBase 计时。
func TestPetAnimates(t *testing.T) {
	pet := NewPet(24)
	if pet.State() != PetIdle {
		t.Fatalf("initial state = %v, want idle", pet.State())
	}

	// 推进到眨眼窗口内，blink 应大于 0。
	pet.Advance(pet.blinkBase.Add(petBlinkPeriod - petBlinkSpan/2))
	if pet.blink <= 0 {
		t.Fatalf("blink = %v, want > 0 during blink window", pet.blink)
	}

	// 眨眼窗口之前应完全睁眼。
	pet2 := NewPet(24)
	pet2.Advance(pet2.blinkBase.Add(100 * time.Millisecond))
	if pet2.blink != 0 {
		t.Fatalf("blink = %v at start of cycle, want 0", pet2.blink)
	}
}

// 运行中也要眨眼：小尺寸下颜色变化不明显，眨眼是唯一的活动感。
func TestPetBlinksWhileWorking(t *testing.T) {
	pet := NewPet(24)
	pet.SetState(PetWorking)
	pet.Advance(pet.blinkBase.Add(petBlinkPeriod - petBlinkSpan/2))
	if pet.blink <= 0 {
		t.Fatalf("blink = %v while working, want > 0", pet.blink)
	}
}

// 状态切换必须重置动作相位，避免动效跳变；眨眼计时不受影响。
func TestPetStateReset(t *testing.T) {
	pet := NewPet(24)
	pet.SetState(PetWorking)
	pet.Advance(pet.startedAt.Add(200 * time.Millisecond))
	if pet.phase == 0 {
		t.Fatal("phase did not advance")
	}
	blinkBase := pet.blinkBase
	pet.SetState(PetThinking)
	if pet.phase != 0 {
		t.Fatalf("phase = %v after SetState, want 0", pet.phase)
	}
	// 切换状态不能让眨眼重新计时，否则连续切换时眨眼被一直推迟。
	if !pet.blinkBase.Equal(blinkBase) {
		t.Fatal("SetState reset the blink clock")
	}
}

// 完成态眼睛已经眯起，不参与眨眼；思考态与运行态照常眨眼。
func TestPetNoBlinkWhenBusy(t *testing.T) {
	pet := NewPet(24)
	pet.SetState(PetHappy)
	// 把眨眼窗口对齐到庆祝期内，验证它仍然不眨。
	now := pet.startedAt.Add(700 * time.Millisecond)
	pet.blinkBase = now.Add(-(petBlinkPeriod - petBlinkSpan/2))
	pet.Advance(now)
	if pet.State() != PetHappy {
		t.Fatalf("state = %v, want happy during celebration", pet.State())
	}
	if pet.blink != 0 {
		t.Fatalf("happy blink = %v, want 0", pet.blink)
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

// 完成态是递减的三次弹跳，最后落回原位，不会无限循环。
func TestPetHappyBouncesThenSettles(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetHappy)

	// 全程至少跳起一次。
	var peak float32
	for i := 0; i <= 100; i++ {
		pet.Advance(pet.startedAt.Add(time.Duration(float64(petHappyDuration) * float64(i) / 100)))
		peak = max(peak, pet.bob())
	}
	if peak <= 0 {
		t.Fatal("happy never bounced")
	}
	if peak > 100*0.11 {
		t.Fatalf("bounce amplitude %v exceeds 11%% of size", peak)
	}

	// 庆祝结束后自动回到空闲，不再继续弹跳。
	pet.Advance(pet.startedAt.Add(petHappyDuration + 10*time.Millisecond))
	if pet.State() != PetIdle {
		t.Fatalf("state after celebration = %v, want idle", pet.State())
	}
	if pet.bob() != 0 {
		t.Fatalf("bob = %v after celebration, want 0", pet.bob())
	}
}

// 弹跳必须递减：后一次比前一次轻，才像庆祝而不是卡住。
func TestPetHappyBounceDecays(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetHappy)
	// 三个峰值在 t = 1/6, 3/6, 5/6。
	peaks := make([]float32, 3)
	for i := range peaks {
		t := float32(2*i+1) / 6
		pet.Advance(pet.startedAt.Add(time.Duration(float64(petHappyDuration) * float64(t))))
		peaks[i] = pet.bob()
	}
	if !(peaks[0] > peaks[1] && peaks[1] > peaks[2]) {
		t.Fatalf("bounces do not decay: %v", peaks)
	}
}

// 小尺寸不位移：标题栏里几像素的抖动读起来像渲染故障。
func TestPetSmallSizeDoesNotBob(t *testing.T) {
	for _, state := range []PetState{PetWorking, PetHappy} {
		pet := NewPet(26)
		pet.SetState(state)
		for i := 0; i <= 20; i++ {
			pet.Advance(pet.startedAt.Add(time.Duration(i) * 70 * time.Millisecond))
			if pet.bob() != 0 {
				t.Fatalf("state %v bobbed %v at 26px", state, pet.bob())
			}
		}
	}
}

// 小尺寸下四个状态必须能区分：靠眼睛形状，不靠变色。
func TestPetSmallSizeStatesDiffer(t *testing.T) {
	theme := LightTheme()
	// 身体颜色必须一致：同一只宠物不该在不同状态变成另一个东西。
	for _, state := range []PetState{PetIdle, PetWorking, PetThinking, PetHappy} {
		pet := NewPet(petSize)
		pet.SetState(state)
		if c := pet.solid(theme); c != theme.Accent {
			t.Fatalf("state %v changed the body color to %v", state, c)
		}
	}
	// 眼睛高度必须两两不同，否则小尺寸下没有可读的状态信号。
	heights := make(map[float32]PetState, 4)
	for _, state := range []PetState{PetIdle, PetWorking, PetThinking, PetHappy} {
		pet := NewPet(petSize)
		pet.SetState(state)
		// 取动作周期中点，避开呼吸的两个端点。
		if period := pet.period(); period > 0 {
			pet.Advance(pet.startedAt.Add(period / 2))
		} else {
			pet.Advance(pet.startedAt)
		}
		h := pet.eyeHeight()
		if other, dup := heights[h]; dup {
			t.Fatalf("states %v and %v have the same eye height %.2f", other, state, h)
		}
		heights[h] = state
	}
}

// 空闲不位移，也不错位眼睛。
func TestPetIdleStaysStill(t *testing.T) {
	pet := NewPet(100)
	pet.Advance(pet.startedAt.Add(500 * time.Millisecond))
	if pet.bob() != 0 || pet.eyeOffset(0) != 0 || pet.eyeOffset(1) != 0 {
		t.Fatalf("idle moved: bob=%v offsets=%v/%v", pet.bob(), pet.eyeOffset(0), pet.eyeOffset(1))
	}
}

// 空闲没有周期动作，但仍要为眨眼排帧。
func TestPetIdleSchedulesBlinkFrames(t *testing.T) {
	pet := NewPet(26)
	if delay := pet.nextFrame(pet.startedAt); delay <= 0 {
		t.Fatal("idle scheduled no frame, blink would never show")
	}
	// 眨眼窗口内用更高帧率推进，否则眨眼会被跳帧跨过。
	pet.Advance(pet.blinkBase.Add(petBlinkPeriod - petBlinkSpan/2))
	if delay := pet.nextFrame(pet.blinkBase.Add(petBlinkPeriod - petBlinkSpan/2)); delay > 40*time.Millisecond {
		t.Fatalf("blink frame delay = %v, want <= 40ms", delay)
	}
}

// 完成庆祝结束后必须停止排帧，否则会永远重绘。
func TestPetStopsFramesAfterCelebration(t *testing.T) {
	pet := NewPet(100)
	pet.SetState(PetHappy)
	now := pet.startedAt.Add(petHappyDuration + time.Second)
	pet.Advance(now)
	if pet.State() != PetIdle {
		t.Fatalf("state = %v, want idle", pet.State())
	}
	// 空闲只排眨眼帧，不再为动作排帧。
	if delay := pet.nextFrame(now); delay <= 0 || delay > petBlinkPeriod {
		t.Fatalf("idle frame delay = %v, want within one blink period", delay)
	}
}

// 发送按钮的颜色必须由 MyGo 的 Transition 驱动，而不是手写进度。
// 手写进度只能靠外部重绘推进，停手就卡在半路。
func TestComposerSendButtonTransitions(t *testing.T) {
	c := NewComposer()
	// 同一个 Tester 跨帧保留旧状态，Transition 才能插值。
	tester := myui.NewTester(func(ctx *myui.Context) {
		c.View(ctx, LightTheme(), nil, nil, false, func(string) {}, func(string) {}, nil, 0)
	}, 480, 200)
	tester.Frame()
	emptyColor := buttonColor(t, tester)

	// 输入后立即渲染：颜色应处于过渡中，不等于旧色也不等于终色。
	c.draft = "你好"
	tester.Frame()
	midColor := buttonColor(t, tester)
	if midColor == emptyColor {
		t.Fatal("send button jumped to its final color without a transition")
	}

	// 推进到动画结束，颜色应到位且不再变化。
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	settled := buttonColor(t, tester)
	if settled == midColor {
		t.Fatal("send button color did not settle")
	}
	tester.Advance(500 * time.Millisecond)
	tester.Frame()
	if again := buttonColor(t, tester); again != settled {
		t.Fatal("send button color kept changing after settling")
	}
}

// buttonColor 取发送按钮底部的像素（避开中间的箭头与圆角）。
func buttonColor(t *testing.T, tester *myui.Tester) [4]uint8 {
	t.Helper()
	rect, ok := tester.Find(locales.ActionSend())
	if !ok {
		t.Fatal("send button not found")
	}
	img := tester.Image()
	// 靠近底边、水平居中：圆角之外，箭头之上。
	x, y := int(rect.X+rect.W/2), int(rect.Y+rect.H-5)
	r, g, bl, _ := img.At(x, y).RGBA()
	return [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 255}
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
