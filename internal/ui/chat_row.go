package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 回复尾部只放图标；等剪贴板确认后才显示反馈，且不移动正文。
func replyCopyAction(c *ui.Context, theme Theme, id, text string) {
	msg := locales.In(c.Locale())
	ui.Row(c).Key("copy-" + id).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
		button := quietAction(c, theme, msg.CopyReply(), true).Size(28, 28)
		type feedback struct {
			until  time.Time
			failed bool
		}
		result := ui.Local(button, "clipboard-feedback", func() feedback { return feedback{} })
		now := c.Now()
		show := result.until.After(now)
		label, ink := msg.CopyReply(), theme.TextMuted
		if show {
			label, ink = msg.ReplyCopied(), theme.Success
			if result.failed {
				label, ink = msg.ReplyCopyFailed(), theme.Danger
			}
			c.After(result.until.Sub(now))
		}
		copied := show && !result.failed
		button.Tooltip(label).DrawOver(func(p *ui.Painter, r ui.Rect) {
			x, y := r.X+(r.W-16)/2, r.Y+(r.H-16)/2
			color := nrgba(ink)
			if copied {
				p.Line(x+3, y+8, x+7, y+12, 1.5, color)
				p.Line(x+7, y+12, x+14, y+4, 1.5, color)
				return
			}
			p.Line(x+2, y+9, x+2, y+2, 1.25, color)
			p.Line(x+2, y+2, x+9, y+2, 1.25, color)
			p.Stroke(ui.Rect{X: x + 5, Y: y + 5, W: 9, H: 9}, color, 1.5, 1.25)
		})
		if button.Clicked() {
			c.WriteClipboardThen(text, func(err error) {
				*result = feedback{until: now.Add(2 * time.Second), failed: err != nil}
			})
		}
		if show {
			ui.Text(c, label).Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(ink))
		}
	})
}
