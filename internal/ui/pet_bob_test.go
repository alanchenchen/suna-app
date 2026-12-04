package ui

import (
	"testing"
	"time"

	ui "github.com/egoist/mygo/ui"
)

// 浮动只移动绘制，不改变布局：空对话里的文案不能跟着一起晃。
func TestPetBobDoesNotMoveLayout(t *testing.T) {
	var textY [2]float32
	var bodyTop [2]int
	for i, phase := range []float32{0.25, 0.75} {
		pet := NewPet(petSizeEmpty)
		pet.SetState(PetWorking)
		period := pet.period()
		pet.Advance(pet.startedAt.Add(time.Duration(float64(period) * float64(phase))))
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().AlignItems(ui.Center).Gap(20).Children(func() {
				pet.View(c, LightTheme())
				ui.Text(c, "caption")
			})
		}, 400, 400)
		tester.Frame()
		rect, ok := tester.Find("caption")
		if !ok {
			t.Fatal("caption not found")
		}
		textY[i] = rect.Y
		bodyTop[i] = firstInkRow(tester, int(rect.X+rect.W/2))
	}
	if textY[0] != textY[1] {
		t.Fatalf("bob moved the layout: caption Y %.1f -> %.1f", textY[0], textY[1])
	}
	if bodyTop[0] == bodyTop[1] {
		t.Fatalf("bob did not move the drawing: top row %d in both frames", bodyTop[0])
	}
}

// firstInkRow 从顶部向下找第一行非背景像素。
func firstInkRow(tester *ui.Tester, x int) int {
	img := tester.Image()
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		r, g, bl, _ := img.At(x, y).RGBA()
		if r>>8 < 240 || g>>8 < 240 || bl>>8 < 240 {
			return y
		}
	}
	return -1
}
