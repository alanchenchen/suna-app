package ui

import (
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// steeringChips 绘制排队中的运行中消息。
//
// 这些消息还没进入主时间线（只有 applied 后才通过 session.user_message 出现），
// 所以单独显示，让用户知道消息已收到，正在等待当前任务接收。
// 有控制权时提供撤回入口（agent.steerRemove）。
func (c *Composer) steeringChips(ctx *ui.Context, theme Theme, steering []*timeline.Steering, onRemove func(id string)) {
	if len(steering) == 0 {
		return
	}
	ui.Column(ctx).FillWidth().Gap(4).Children(func() {
		for _, item := range steering {
			if !item.Pending() {
				continue
			}
			steer := item
			msg := locales.In(ctx.Locale())
			ui.Row(ctx).Key(steer.ID).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(ctx, msg.SteeringQueued()).Shrink(0).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
				ui.Text(ctx, truncateText(steer.Text, 40)).FontSize(hintFontSize).
					TextColor(nrgba(theme.TextMuted)).Grow(1)
				if steer.CanControl && onRemove != nil {
					quietGlyphAction(ctx, theme, "×", msg.ActionRemoveSteering(), true).OnClick(func() { onRemove(steer.ID) })
				}
			})
		}
	})
}

// truncateText 按字符数截断文本。
func truncateText(text string, maxRunes int) string {
	runes := []rune(text)
	if len(runes) <= maxRunes {
		return text
	}
	return string(runes[:maxRunes]) + "…"
}
