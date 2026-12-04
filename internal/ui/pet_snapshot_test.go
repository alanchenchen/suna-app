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
	}
	frames := []frame{
		{"idle-open", PetIdle, 0},
		{"idle-blink", PetIdle, 0.96},
		{"working-up", PetWorking, 0.25},
		{"working-down", PetWorking, 0.75},
		{"thinking-a", PetThinking, 0.25},
		{"thinking-b", PetThinking, 0.75},
		{"happy-rise", PetHappy, 0.125},
		{"happy-rest", PetHappy, 0.75},
	}
	for _, f := range frames {
		pet := NewPet(160)
		pet.SetState(f.state)
		pet.Advance(pet.startedAt.Add(time.Duration(float64(pet.period()) * float64(f.phase))))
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
