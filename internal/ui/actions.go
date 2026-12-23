package ui

import (
	"image/color"
	"time"

	"github.com/egoist/mygo/ui"
)

// hoverColorTransition 让悬停/选中等颜色变化平滑过渡。只动颜色，不改布局。
var hoverColorTransition = ui.ElementTransition{Duration: 140 * time.Millisecond, Colors: true, Ease: ui.EaseOut}

// actionCursor 只在操作可用时显示手形，不影响文本选择和编辑光标。
func actionCursor(e ui.Element, enabled bool) ui.Element {
	if enabled {
		return e.Cursor(ui.CursorPointer)
	}
	return e
}

func quietAction(c *ui.Context, theme Theme, label string, enabled bool) ui.Element {
	b := actionCursor(ui.ButtonBase(c).Label(label).Disabled(!enabled).
		MinHeight(28).Padding(4, 7).Radius(6).Transition(hoverColorTransition), enabled)
	if enabled && (b.Hovered() || b.Focused()) {
		b.Background(nrgba(theme.Surface))
	}
	return b
}

func quietTextAction(c *ui.Context, theme Theme, label string, enabled bool) ui.Element {
	b := quietAction(c, theme, label, enabled).Shrink(1).MinWidth(0)
	b.Children(func() {
		ui.Text(c, label).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).
			FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	})
	return b
}

// 下拉箭头使用固定尺寸的描边，不受中英文字体基线影响。
func dropdownChevron(c *ui.Context, ink color.NRGBA) {
	ui.Box(c).Role(ui.RoleNone).Size(12, 12).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		x, y := r.X+r.W/2, r.Y+r.H/2
		var path ui.Path
		path.MoveTo(x-3.25, y-1.5).LineTo(x, y+1.75).LineTo(x+3.25, y-1.5)
		p.StrokePath(&path, 1.45, nrgba(ink))
	})
}

func dropdownAction(c *ui.Context, theme Theme, value string, enabled bool, ink color.NRGBA) ui.Element {
	b := quietAction(c, theme, value, enabled).AlignItems(ui.Center).Gap(8).Shrink(1).MinWidth(0)
	b.Children(func() {
		ui.Text(c, value).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1).FontSize(metaFontSize).TextColor(nrgba(ink))
		dropdownChevron(c, theme.TextMuted)
	})
	return b
}

func quietGlyphAction(c *ui.Context, theme Theme, glyph, label string, enabled bool) ui.Element {
	b := quietAction(c, theme, label, enabled).MinWidth(30).Tooltip(label)
	b.Children(func() { ui.Text(c, glyph).Role(ui.RoleNone).FontSize(18).TextColor(nrgba(theme.TextMuted)) })
	return b
}
