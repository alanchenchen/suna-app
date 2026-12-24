package ui

import (
	"image/color"

	"github.com/egoist/mygo/ui"
)

// 用同一套单色线条绘制类别图标，不依赖 emoji 或图标字体。
func processIcon(c *ui.Context, category processCategory, ink color.NRGBA, pulse bool) {
	ui.Box(c).Size(15, 15).Shrink(0).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
		const scale = 1.25
		fg := nrgba(ink)
		fg = fg.Alpha(float32(pulseAlpha(p, pulse)) / 255)
		line := func(x1, y1, x2, y2 float32) { p.Line(r.X+x1*scale, r.Y+y1*scale, r.X+x2*scale, r.Y+y2*scale, 1.5, fg) }
		box := func(x, y, w, h, radius float32) {
			p.Stroke(ui.Rect{X: r.X + x*scale, Y: r.Y + y*scale, W: w * scale, H: h * scale}, fg, radius*scale, 1.5)
		}
		switch category {
		case processReasoning:
			box(1, 1, 10, 10, 5)
			line(6, 3, 6, 6)
			line(6, 6, 8, 7)
		case processCommands:
			box(0.5, 1.5, 11, 9, 1.5)
			line(3, 4, 5, 6)
			line(5, 6, 3, 8)
			line(6.5, 8, 9, 8)
		case processFiles:
			box(2.5, 0.75, 7, 10.5, 1.2)
			line(4.5, 4.5, 7.5, 4.5)
			line(4.5, 7, 7.5, 7)
		case processFilesystem:
			line(1, 4, 1, 10)
			line(1, 10, 11, 10)
			line(11, 10, 11, 4)
			line(11, 4, 6, 4)
			line(6, 4, 4.5, 2.5)
			line(4.5, 2.5, 1, 2.5)
			line(1, 2.5, 1, 4)
		case processSearch:
			box(1, 1, 7.5, 7.5, 3.75)
			line(7.5, 7.5, 11, 11)
		case processNetwork:
			box(1, 1, 10, 10, 5)
			box(4, 1, 4, 10, 2)
			line(1.5, 6, 10.5, 6)
		case processSkill:
			box(1, 2, 5, 8, 1)
			box(6, 2, 5, 8, 1)
		case processSubtask:
			box(1, 1, 3, 3, 1)
			line(2.5, 4, 2.5, 9.5)
			line(2.5, 9.5, 7, 9.5)
			box(7, 8, 4, 3, 1)
		case processExtensions:
			line(4, 1, 4, 4)
			line(8, 1, 8, 4)
			box(3, 4, 6, 5, 2)
			line(6, 9, 6, 11.5)
		default:
			box(1, 1, 10, 10, 2)
			line(3, 4, 9, 4)
			line(3, 8, 9, 8)
		}
	})
}
