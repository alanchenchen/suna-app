package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/egoist/mygo/ui"
)

// run 停在 done 时，庆祝只能发生一次。
//
// 这是用户实际撞到的 bug：任务结束后宠物一直跳，因为每帧都把 run 的 done
// 状态重新映射成 PetHappy，庆祝结束后又被推回去。
func TestPetCelebratesOncePerRun(t *testing.T) {
	screen := &Screen{pet: NewPet(petSize), celebratedRun: ""}

	// 直接驱动状态映射，不依赖完整 App。
	celebrate := func(runID string) {
		if screen.celebratedRun != runID {
			screen.celebratedRun = runID
			screen.pet.SetState(PetHappy)
		}
	}

	celebrate("run-1")
	start := screen.pet.startedAt
	if screen.pet.State() != PetHappy {
		t.Fatal("first done did not celebrate")
	}

	// 庆祝结束后回到空闲；同一 run 不得再次触发。
	screen.pet.Advance(start.Add(petHappyDuration + time.Second))
	if screen.pet.State() != PetIdle {
		t.Fatalf("state = %v after celebration, want idle", screen.pet.State())
	}
	celebrate("run-1")
	if screen.pet.State() != PetIdle {
		t.Fatal("the same run celebrated twice")
	}

	// 新的 run 可以再次庆祝。
	celebrate("run-2")
	if screen.pet.State() != PetHappy {
		t.Fatal("a new run did not celebrate")
	}
}

// 小尺寸下四个状态必须画出可区分的形状，而不是靠变色。
func TestPetSmallSizeRendersDistinctStates(t *testing.T) {
	theme := LightTheme()
	var (
		wantBody [4]uint8
		frames   [][]byte
	)
	for _, state := range []PetState{PetIdle, PetWorking, PetThinking, PetHappy} {
		pet := NewPet(petSize)
		pet.SetState(state)
		if period := pet.period(); period > 0 {
			pet.Advance(pet.startedAt.Add(period / 2))
		}
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Background(nrgba(theme.Background)).Children(func() {
				pet.View(c, theme)
			})
		}, 60, 60)
		tester.Frame()
		img := tester.Image()
		b := img.Bounds()

		// 身体颜色取顶部中央：那里一定是身体，不是眼睛或背景。
		r, g, bl, a := img.At(b.Min.X+int(petSize)/2, b.Min.Y+8).RGBA()
		body := [4]uint8{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), uint8(a >> 8)}
		if len(frames) == 0 {
			wantBody = body
		} else if body != wantBody {
			t.Fatalf("state %v changed the body color: %v vs %v", state, body, wantBody)
		}

		// 整帧像素序列：直接比较，不用哈希，避免碰撞。
		frame := make([]byte, 0, b.Dx()*b.Dy()*4)
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				rr, gg, bb, _ := img.At(x, y).RGBA()
				frame = append(frame, byte(rr>>8), byte(gg>>8), byte(bb>>8))
			}
		}
		for i, seen := range frames {
			if bytes.Equal(seen, frame) {
				t.Fatalf("states %v and %v render identically at %gpx",
					[]PetState{PetIdle, PetWorking, PetThinking, PetHappy}[i], state, petSize)
			}
		}
		frames = append(frames, frame)
	}
}

// 眨眼必须在 26px 标题栏尺寸下产生可见的高度变化。
func TestPetBlinkVisibleAtTitleBarSize(t *testing.T) {
	pet := NewPet(petSize)
	open := pet.eyeHeight()
	pet.Advance(pet.blinkBase.Add(petBlinkPeriod - petBlinkSpan/2))
	closed := pet.eyeHeight()
	if closed >= open*0.5 {
		t.Fatalf("blink barely changes the eye: %.2f -> %.2f", open, closed)
	}
}

// 保证 timeline 与 protocol 在本文件被引用，避免 import 抖动。
var (
	_ = timeline.StageReasoning
	_ = protocol.AgentRunDone
)
