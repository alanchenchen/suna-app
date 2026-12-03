package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

const (
	settingsToastSuccessTimeout = 2 * time.Second
	settingsToastErrorTimeout   = 4 * time.Second
	// Settings tabs have a stable height, so the overlay starts below them even
	// when their labels shrink in a narrow window.
	settingsTabsHeight float32 = 28
	settingsToastTop           = 16 + settingsTabsHeight + 8
)

func settingsToast(id, title, kind string) ui.Toast {
	timeout := settingsToastSuccessTimeout
	if kind == "error" {
		timeout = settingsToastErrorTimeout
	}
	return ui.Toast{ID: id, Title: title, Type: kind, Timeout: timeout}
}

// topToasts 在内容顶部浮层显示反馈，不挤动聊天或设置布局。
func topToasts(c *ui.Context, theme Theme, top float32) {
	msg := locales.In(c.Locale())
	ui.ToastViewportBase(c, func(viewport ui.Element, toasts []ui.Toast) {
		viewport.Justify(ui.Start).AlignItems(ui.Center).Padding(top, 16, 12, 16).Gap(8)
		for _, toast := range toasts {
			t := toast
			parts := ui.ToastBase(c, t)
			parts.Root.Row().AlignItems(ui.Center).Gap(10).Padding(8, 12).Radius(10).MaxWidth(520).MaxWidthPercent(100).
				Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border)).Shadow(0, 3, 12, 0, nrgba(theme.Shadow)).Children(func() {
				ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c, t.Title).FillWidth().TextColor(nrgba(theme.Text))
					if t.Description != "" {
						ui.Text(c, t.Description).FillWidth().TextColor(nrgba(theme.TextMuted))
					}
				})
				if t.Action != "" {
					actionCursor(parts.ActionButton().Padding(4), true).Children(func() { ui.Text(c, t.Action) })
				}
				actionCursor(parts.CloseButton().Label(msg.ToastClose()).Size(26, 26).Shrink(0).Tooltip(msg.ToastClose()), true).
					Children(func() { ui.Text(c, "×").Role(ui.RoleNone).FontSize(18).TextColor(nrgba(theme.TextMuted)) })
			})
		}
	})
}
