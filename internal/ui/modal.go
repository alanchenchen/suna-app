package ui

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 弹窗统一进出场：面板从 0.96 放大到 1 并淡入淡出，背景遮罩同步淡入淡出。
// 用 DialogBase 替代 Modal，才能拿到 panel / backdrop 两个元素加 Transition。
var (
	modalBackdropTransition = ui.ElementTransition{
		Duration: 160 * time.Millisecond, Ease: ui.EaseOut,
		Enter: &ui.Motion{Opacity: 0}, Exit: &ui.Motion{Opacity: 0},
	}
	modalPanelTransition = ui.ElementTransition{
		Duration: 180 * time.Millisecond, Ease: ui.EaseOut,
		Enter: &ui.Motion{Scale: 0.96, Opacity: 0}, Exit: &ui.Motion{Scale: 0.96, Opacity: 0},
	}
)

// modalDialog 是与 ui.Modal 外观一致、但带进出场过渡的确认弹窗。
// 返回 panel 元素，调用方可以继续设置 Label。
func modalDialog(c *ui.Context, open *bool, fn func()) ui.Element {
	t := c.Theme()
	return ui.DialogBase(c, open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, 0.4)).Transition(modalBackdropTransition)
		width, height := c.Size()
		panel.Padding(t.Space(5)).Gap(t.Space(3)).Radius(t.Space(2.5)).
			Background(t.Background).MaxWidth(width-t.Space(10)).MaxHeight(height-t.Space(10)).
			Shadow(0, 10, 30, 0, ui.RGBA(0, 0, 0, 0.3)).
			Transition(modalPanelTransition)
		fn()
	})
}
