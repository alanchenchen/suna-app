package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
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
