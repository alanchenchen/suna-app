package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// usageSummary 把用量、后台摘要和手动压缩放在同一个入口。
// usageSummary 绘制上下文摘要。supportCompact 只控制提示文案是否出现：
// 压缩入口在 ··· 菜单，弹层里不放可点动作。
func usageSummary(c *ui.Context, theme Theme, u timeline.Usage, state *protocol.CompactState, supportCompact, narrow bool) {
	msg := locales.In(c.Locale())
	label, text := msg.UsageContext(), msg.UsageContext()
	pct := u.ContextPercent()
	if u.ContextWindow > 0 {
		label = msg.UsageContextSummary(strconv.Itoa(pct))
		text = label
		if narrow {
			text = strconv.Itoa(pct) + "%"
		}
	}
	short, detail := compactContextStatus(msg, state)
	tooltip := label
	if short != "" {
		tooltip += " · " + short
	}
	button := quietAction(c, theme, label, true).AlignItems(ui.Center).Gap(6).Shrink(0)
	open := ui.Local(button, "usage-details", func() bool { return false })
	ink := theme.TextMuted
	if pct >= 90 {
		ink = theme.Danger
	}
	button.Tooltip(tooltip).Expanded(*open).Children(func() {
		contextMeter(c, theme, pct)
		if !narrow || u.ContextWindow > 0 {
			ui.Text(c, text).SingleLine().FontSize(hintFontSize).TextColor(nrgba(ink))
		}
		if short != "" {
			if narrow {
				ui.Box(c).Size(5, 5).Radius(3).Role(ui.RoleNone).Background(nrgba(theme.Accent))
			} else {
				ui.Text(c, "· "+short).SingleLine().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
		}
	})
	button.OnClick(func() { *open = !*open })
	if !*open {
		return
	}
	ui.PopoverBase(c, button, open, func(panel ui.Element) {
		panel.AttachTo(button, ui.AnchorTopEnd, ui.AnchorBottomEnd).Margin(0, 0, 8, 0).
			Label(msg.UsageContext()).Width(260).MaxWidthPercent(92).Padding(14).Gap(9).Radius(10).
			Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border)).Shadow(0, 8, 28, 0, nrgba(theme.Shadow)).
			// 进出场只做淡入与 4px 上移，不随内容变化动画尺寸。
			Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Ease: ui.EaseOut, Position: true,
				Enter: &ui.Motion{Y: 4, Opacity: 0}, Exit: &ui.Motion{Y: 4, Opacity: 0}})
		// 单层：不再在浮层里铺第二块底色，分组靠分隔线与留白。
		if u.ContextWindow > 0 {
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(6).Children(func() {
				ui.Text(c, strconv.Itoa(pct)+"%").FontSize(18).Bold().TextColor(nrgba(pctColor(theme, pct)))
				ui.Text(c, msg.UsageContext()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint)).Grow(1)
				ui.Text(c, fmt.Sprintf("%s / %s", formatTokens(u.ContextTokens), formatTokens(u.ContextWindow))).
					FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			})
			ui.Box(c).FillWidth().Height(4).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, nrgba(theme.BorderStrong), 2)
				if pct > 0 {
					r.W *= float32(min(pct, 100)) / 100
					p.Fill(r, nrgba(pctColor(theme, pct)), 2)
				}
			})
		} else {
			ui.Text(c, msg.UsageContextUnknown()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		}
		if detail != "" {
			ui.Text(c, detail).FillWidth().Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
		if u.TurnRequests > 0 {
			ui.Box(c).FillWidth().Height(1).Background(nrgba(theme.Border)).Margin(1, 0, 1, 0)
			ui.Row(c).FillWidth().AlignItems(ui.End).Gap(6).Children(func() {
				ui.Text(c, msg.UsageThisTurn()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint)).Grow(1)
				if u.TurnElapsedMs != nil {
					ui.Text(c, formatElapsed(msg, time.Duration(*u.TurnElapsedMs)*time.Millisecond)).
						FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
				}
			})
			if speed, ok := u.TurnSpeed(); ok {
				usageDetail(c, theme, msg.UsageSpeed(), msg.UsageTokenPerSecond(fmt.Sprintf("%.0f", speed)))
			} else if u.TurnOutputTokens > 0 {
				// 首末 token 或 decode 区间无效时不编造速度，显示占位符。
				usageDetail(c, theme, msg.UsageSpeed(), msg.UsageSpeedUnknown())
			}
			if first := u.TurnFirstToken(); first > 0 {
				usageDetail(c, theme, msg.UsageFirstToken(), formatElapsed(msg, first))
			}
			usageDetail(c, theme, msg.UsageInput(), turnInputLabel(msg, u))
			usageDetail(c, theme, msg.UsageOutput(), formatTokens(u.TurnOutputTokens))
		}
		if supportCompact {
			// 只留一句提示：压缩是不可逆操作，不在弹层里放按钮，
			// 避免滑过上下文条时误触。
			ui.Text(c, msg.CompactEntryHint()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		}
	})
}

// pctColor 按占用分档：全灰时它看起来像一个电池图标，而不是一个会变的量。
func pctColor(theme Theme, percent int) color.NRGBA {
	switch {
	case percent >= 90:
		return theme.Danger
	case percent >= 50:
		return theme.Accent
	}
	return theme.Text
}

// contextMeter 是上下文占用条。
//
// 按占用分档着色，与弹层里的数字同色。
func contextMeter(c *ui.Context, theme Theme, percent int) {
	track := theme.BorderStrong
	ink := pctColor(theme, percent)
	ui.Box(c).Size(17, 8).Shrink(0).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
		p.Fill(r, nrgba(track), 2.5)
		if percent > 0 {
			fill := r
			fill.W *= float32(min(percent, 100)) / 100
			p.Fill(fill, nrgba(ink), 2.5)
		}
	})
}

func usageDetail(c *ui.Context, theme Theme, label, value string) {
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).Grow(1).MinWidth(0).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		ui.Text(c, value).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
	})
}
