package ui

import (
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

func fillCircle(p *ui.Painter, cx, cy, radius float32, c ui.Color) {
	p.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: 2 * radius, H: 2 * radius}, c, radius)
}

// drawCup 画一只冒热气的茶杯。图形只有 24px，所以刻意少细节、大轮廓：
// 杯身、杯口、细描边杯柄、茶包、三缕粗蒸汽与糖粒；靠运动与姿态区分阶段。
// 参数来自 ps；now 驱动周期，pulse 是换句时整杯轻跳的脉冲。
func drawCup(p *ui.Painter, r ui.Rect, theme Theme, ps cupParams, now time.Time, pulse float32) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	k := r.W / statusGlyphSize
	cx := r.X + r.W/2

	bodyW := 12.6 * k
	bodyH := 8.2 * k
	if ps.squash > 0 {
		s := float32(math.Sin(2 * math.Pi * float64(glyphPhase(now, cupPeriodSquash))))
		bodyW *= 1 + 0.08*ps.squash*s
		bodyH *= 1 - 0.08*ps.squash*s
	}
	bob := -0.5 * k * float32(math.Sin(2*math.Pi*float64(glyphPhase(now, cupPeriodBob)))) *
		clamp01(0.2+0.8*ps.steam)
	tilt := float32(5) * ps.tilt * float32(math.Sin(2*math.Pi*float64(glyphPhase(now, cupPeriodTilt))))
	bounce := -2.0 * k * pulse

	bodyCenterY := r.Y + r.H*0.62 + bounce + bob
	bodyTop := bodyCenterY - bodyH/2
	bodyBottom := bodyTop + bodyH
	bodyRect := ui.Rect{X: cx - bodyW/2, Y: bodyTop, W: bodyW, H: bodyH}
	topRadius := 1.3 * k
	bottomRadius := 3.8 * k

	p.Transform(ui.Rotation(tilt), cx, bodyBottom, func() {
		// 杯底阴影：一小片椭圆，让杯子有落地感。
		shadow := blend(theme.Background, theme.Text, 0.32)
		shadow.A = 0x34
		p.Transform(ui.Scaling(1.0, 0.28), cx, bodyBottom+0.5*k, func() {
			fillCircle(p, cx, bodyBottom+0.5*k, bodyW*0.46, nrgba(shadow))
		})

		// 杯柄：右侧一只细描边圆环耳，内半边被杯身压住，读成 C 形把手。
		// 描边而不是实心，避免 24px 下又变成“胖手”。
		handleColor := blend(theme.Accent, theme.Text, 0.2)
		handleW := 4.0 * k
		handleH := 4.4 * k
		p.Stroke(ui.Rect{X: cx + bodyW/2 - handleW*0.28, Y: bodyTop + bodyH*0.26, W: handleW, H: handleH},
			nrgba(handleColor), handleH*0.5, 1.05*k)

		// 杯身：品牌紫渐变（上亮下略深），圆角底。
		p.FillRadii(bodyRect, [4]float32{topRadius, topRadius, bottomRadius, bottomRadius},
			nrgba(blend(theme.Accent, hex("#A7C1FA"), 0.4)))
		// 底部渐深的一层：从杯身中部开始向下过渡，做出陶杯的体积。
		deep := blend(theme.Accent, theme.Text, 0.18)
		p.FillRadii(ui.Rect{X: bodyRect.X, Y: bodyTop + bodyH*0.45, W: bodyW, H: bodyH * 0.55},
			[4]float32{0, 0, bottomRadius, bottomRadius},
			nrgba(withAlpha(deep, 0x50)))
		// 左上高光：一条白胶囊，1x 下才看得见体积。
		p.Fill(ui.Rect{X: bodyRect.X + bodyW*0.15, Y: bodyRect.Y + bodyH*0.20, W: bodyW * 0.30, H: bodyH * 0.15},
			nrgba(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x52}), bodyH*0.075)

		// 杯口：一圈比杯身稍宽的亮边 + 里面一档暗的茶面，区分杯里杯外。
		rimW := bodyW * 1.12
		rimY := bodyTop - 0.78*k
		p.FillRadii(ui.Rect{X: cx - rimW/2, Y: rimY, W: rimW, H: 1.5 * k},
			[4]float32{0.75 * k, 0.75 * k, 0.55 * k, 0.55 * k},
			nrgba(blend(theme.Accent, theme.Background, 0.64)))
		p.FillRadii(ui.Rect{X: cx - bodyW*0.44, Y: rimY + 0.36*k, W: bodyW * 0.88, H: 0.88 * k},
			[4]float32{0.44 * k, 0.44 * k, 0.38 * k, 0.38 * k},
			nrgba(blend(theme.Accent, theme.Text, 0.3)))

		// 茶面涟漪：茶包浸着的时候，杯口茶面上荡开两圈椭圆涟漪；不下拉
		// 小标签——24px 下标签会读成一只“多余的把手”。
		if ps.dip > 0.03 {
			u := glyphPhase(now, cupPeriodDip)
			surfaceY := rimY + 0.8*k
			rippleColor := blend(theme.Accent, theme.Background, 0.72)
			for i := 0; i < 2; i++ {
				uu := u + float32(i)*0.5
				uu -= float32(math.Floor(float64(uu)))
				r := (1.1 + 2.2*uu) * k
				a := ps.dip * (1 - uu) * 0.8
				if a <= 0.02 {
					continue
				}
				ring := withAlpha(rippleColor, uint8(clamp01(a)*255+0.5))
				p.Transform(ui.Scaling(1.2, 0.42), cx, surfaceY, func() {
					p.Stroke(ui.Rect{X: cx - r, Y: surfaceY - r, W: 2 * r, H: 2 * r}, nrgba(ring), r, 0.9*k)
				})
			}
		}

		// 蒸汽：三缕粗卷曲，线宽 1.5 单位，24px 下也能看清空气在动。
		if ps.steam > 0.03 {
			steamColor := blend(theme.TextMuted, theme.Text, 0.35)
			for i := 0; i < 3; i++ {
				u := glyphPhase(now, cupPeriodSteam) + float32(i)*0.31
				u -= float32(math.Floor(float64(u)))
				a := ps.steam * (1 - u*0.5)
				if a <= 0.02 {
					continue
				}
				sway := float32(math.Sin(float64(u)*2*math.Pi+float64(i)*1.7)) * 1.5 * k
				sx := cx + (float32(i)-1)*bodyW*0.26 + sway*0.4
				sy := rimY - 0.5*k - u*5.6*k
				var path ui.Path
				path.MoveTo(sx, sy)
				path.QuadTo(sx+1.6*k, sy-1.5*k, sx, sy-2.9*k)
				path.QuadTo(sx-1.6*k, sy-4.2*k, sx+sway*0.5, sy-5.2*k)
				strong := nrgba(withAlpha(steamColor, uint8(clamp01(0.78*a)*255+0.5)))
				faint := nrgba(withAlpha(steamColor, uint8(clamp01(0.2*a)*255+0.5)))
				p.StrokePathGradient(&path, 1.5*k, ui.LinearGradient{
					From:  faint,
					To:    strong,
					Angle: 180,
				})
			}
		}

		// 糖粒：紫、暖黄交替，从杯口上方落进杯里。
		if ps.sugar > 0.03 {
			for i := 0; i < 4; i++ {
				u := glyphPhase(now, cupPeriodSugar) + float32(i)*0.27
				u -= float32(math.Floor(float64(u)))
				a := ps.sugar * (1 - u*0.4)
				sy := rimY - 5.4*k + u*4.0*k
				sx := cx + (float32(i)-1.5)*bodyW*0.2
				size := (0.52 + 0.15*float32(math.Sin(float64(u)*6.3))) * k
				tint := blend(theme.Accent, theme.Background, 0.06)
				if i%2 == 1 {
					tint = blend(hex("#F2B24A"), theme.Background, 0.1)
				}
				tint.A = uint8(clamp01(0.9*a)*255 + 0.5)
				fillCircle(p, sx, sy, size, nrgba(tint))
			}
		}
	})
}
