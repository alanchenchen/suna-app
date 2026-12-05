package ui

import (
	"image/png"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// 渲染宠物在各状态、各相位下的样子，供人工检查动效幅度是否合适。
//
// SNAPSHOT=1 go test -run TestSnapshotPetPhases ./internal/ui
func TestSnapshotPetPhases(t *testing.T) {
	if os.Getenv("SNAPSHOT") == "" {
		t.Skip("set SNAPSHOT=1 to render pet phases")
	}
	type frame struct {
		name  string
		state PetState
		phase float32
		// blink 把眨眼窗口对齐到该帧，验证闭眼形状。
		blink bool
	}
	frames := []frame{
		{"idle-open", PetIdle, 0, false},
		{"idle-blink", PetIdle, 0, true},
		{"working-up", PetWorking, 0.25, false},
		{"working-down", PetWorking, 0.75, false},
		{"working-blink", PetWorking, 0, true},
		{"thinking-a", PetThinking, 0.25, false},
		{"thinking-b", PetThinking, 0.75, false},
		{"happy-rise", PetHappy, 0.17, false},
		{"happy-fall", PetHappy, 0.5, false},
		{"happy-rest", PetHappy, 0.98, false},
	}
	for _, f := range frames {
		pet := NewPet(160)
		pet.SetState(f.state)
		now := pet.startedAt
		if f.state == PetHappy {
			now = pet.startedAt.Add(time.Duration(float64(petHappyDuration) * float64(f.phase)))
		} else if period := pet.period(); period > 0 {
			now = pet.startedAt.Add(time.Duration(float64(period) * float64(f.phase)))
		}
		if f.blink {
			// 把眨眼窗口的中心对齐到当前时刻。
			pet.blinkBase = now.Add(-(petBlinkPeriod - petBlinkSpan/2))
		}
		pet.Advance(now)
		file, err := os.Create("snap-pet-" + f.name + ".png")
		if err != nil {
			t.Fatal(err)
		}
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Center().Background(nrgba(LightTheme().Background)).Children(func() {
				pet.View(c, LightTheme())
			})
		}, 320, 400)
		tester.Frame()
		if err := png.Encode(file, tester.Image()); err != nil {
			t.Fatal(err)
		}
		file.Close()
	}
}
