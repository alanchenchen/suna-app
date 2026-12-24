package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 回复尾部只放图标；等剪贴板确认后才显示反馈，且不移动正文。
//
// 平时淡出到几乎不可见，鼠标移到这条回复上才完全显现：常驻一个 28px
// 图标会在正文与工具行之间多出一条突兀的标记。不直接隐藏：隐藏会让
// 键盘用户无法聚焦到这个按钮，可访问性就退化了。复制中与刚复制完仍完整显示。
//
// 占一行靠右：绝对定位会脱离布局，正文最后一行写到按钮下面。
// 外层 Row 已经撑满，这里不再 FillWidth，否则会把用时挤到下一行。
func replyCopyAction(c *ui.Context, theme Theme, id, text string) {
	msg := locales.In(c.Locale())
	row := ui.Row(c).Key("copy-" + id).Shrink(0).Gap(5).AlignItems(ui.Center)
	type feedback struct {
		until  time.Time
		failed bool
	}
	state := ui.Local(row, "clipboard-feedback", func() feedback { return feedback{} })
	now := c.Now()
	show := state.until.After(now)
	if show {
		c.After(state.until.Sub(now))
	}
	// 悬停整条回复而不是按钮本身：按钮淡出时收不到悬停。
	// 透明度的变化用 AnimateTo（纯透明度，不动布局），避免悬停时硬切。
	visible := row.Hovered() || row.Focused() || show
	target := float32(0.28)
	if visible {
		target = 1
	}
	row.Opacity(row.AnimateTo("copy-opacity", target, ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut, NonMotion: true}))
	row.Children(func() {
		button := quietAction(c, theme, msg.CopyReply(), true).Size(28, 28)
		label, ink := msg.CopyReply(), theme.TextMuted
		if show {
			label, ink = msg.ReplyCopied(), theme.Success
			if state.failed {
				label, ink = msg.ReplyCopyFailed(), theme.Danger
			}
		}
		copied := show && !state.failed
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
				*state = feedback{until: now.Add(2 * time.Second), failed: err != nil}
			})
		}
		if show {
			ui.Text(c, label).Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(ink))
		}
	})
}
