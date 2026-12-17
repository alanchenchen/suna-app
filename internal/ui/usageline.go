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
		contextMeter(c, theme, pct, ink)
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
			Label(msg.UsageContext()).Width(282).MaxWidthPercent(92).Padding(14).Gap(12).Radius(12).
			Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border)).Shadow(0, 6, 24, 0, nrgba(theme.Shadow))
		ui.Text(c, msg.UsageContext()).Role(ui.RoleHeading).Bold().FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Column(c).FillWidth().Padding(10).Gap(7).Radius(8).Background(nrgba(theme.Surface)).Children(func() {
			if u.ContextWindow > 0 {
				usageDetail(c, theme, msg.UsageContextEstimate(), formatPercent(c.Locale(), float64(pct)/100))
				ui.Box(c).FillWidth().Height(5).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
					p.Fill(r, nrgba(theme.BorderStrong), 3)
					if pct > 0 {
						r.W *= float32(min(pct, 100)) / 100
						fill := theme.Accent
						if pct >= 90 {
							fill = theme.Danger
						}
						p.Fill(r, nrgba(fill), 3)
					}
				})
				ui.Text(c, fmt.Sprintf("%s / %s", formatTokens(u.ContextTokens), formatTokens(u.ContextWindow))).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			} else {
				ui.Text(c, msg.UsageContextUnknown()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
			}
			if detail != "" {
				ui.Text(c, detail).FillWidth().Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
		})
		if u.TurnRequests > 0 {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, msg.UsageThisTurn()).FontSize(hintFontSize).Bold().TextColor(nrgba(theme.TextMuted))
				// 关心成本的人先看速度与计费量：输入是三次请求实际计费的
				// 总和（不是上下文大小），缓存命中紧挨着它，一眼看出省了多少。
				if speed := u.TurnSpeed(); speed > 0 {
					usageDetail(c, theme, msg.UsageSpeed(), msg.UsageTokenPerSecond(fmt.Sprintf("%.0f", speed)))
				}
				if u.TurnFirstTokenMs > 0 {
					usageDetail(c, theme, msg.UsageFirstToken(), formatElapsed(msg, time.Duration(u.TurnFirstTokenMs)*time.Millisecond))
				}
				usageDetail(c, theme, msg.UsageInput(), turnInputLabel(msg, u))
				usageDetail(c, theme, msg.UsageOutput(), formatTokens(u.TurnOutputTokens))
			})
		}
		if supportCompact {
			ui.Box(c).FillWidth().Height(1).Background(nrgba(theme.Border))
			// 只留一句提示：压缩是不可逆操作，不在弹层里放按钮，
			// 避免滑过上下文条时误触。
			ui.Text(c, msg.CompactEntryHint()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
	})
}

// contextMeter 是上下文占用条。
//
// 按占用分档着色：全灰时它看起来像一个电池图标，而不是一个会变的量。
// 不到一半是中性灰，过半转 accent，接近上限转 danger。
func contextMeter(c *ui.Context, theme Theme, percent int, ink color.NRGBA) {
	track := theme.BorderStrong
	switch {
	case percent >= 90:
		ink = theme.Danger
	case percent >= 50:
		ink = theme.Accent
	}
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
