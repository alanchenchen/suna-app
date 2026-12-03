package ui

import (
	"image/color"

	"github.com/egoist/mygo/ui"
)

// mygoTheme 把 App 的配色映射成 MyGo 控件主题。
//
// 必须做这层映射：MyGo 的按钮、输入框、滚动条等控件读取的是 ui.Theme，
// 不映射的话它们会用系统默认蓝，与品牌色冲突。
func mygoTheme(t Theme) *ui.Theme {
	return &ui.Theme{
		Dark:           t.Dark,
		Background:     nrgba(t.Background),
		Surface:        nrgba(t.Surface),
		SurfaceHover:   nrgba(shift(t.Surface, 0.04)),
		SurfacePressed: nrgba(shift(t.Surface, 0.08)),
		Border:         nrgba(t.Border),
		Text:           nrgba(t.Text),
		TextMuted:      nrgba(t.TextMuted),
		Accent:         nrgba(t.Accent),
		AccentHover:    nrgba(shift(t.Accent, 0.06)),
		AccentPressed:  nrgba(shift(t.Accent, 0.12)),
		AccentText:     nrgba(t.Background),
		Danger:         nrgba(t.Danger),
		Success:        nrgba(t.Success),
		Selection:      nrgba(withAlpha(t.Accent, 0x40)),
		Focus:          nrgba(t.Accent),
		FocusRingWidth: 1.5,
		// 焦点环画在边缘上，不用默认的外扩，视觉更克制。
		FocusRingOffset: 0,
		Inverse:         nrgba(t.Text),
		InverseText:     nrgba(t.Background),
		Scrollbar:       nrgba(withAlpha(t.TextMuted, 0x60)),
		ScrollbarWidth:  6,
		Radius:          8,
		Spacing:         4,
		FontSize:        bodyFontSize,
	}
}

// shift 把颜色按比例向白或黑移动，用于派生 hover / pressed 态。
//
// amount 为正向白移动，为负向黑移动；范围 0..1。
func shift(c color.NRGBA, amount float32) color.NRGBA {
	if amount > 0 {
		return mix(c, color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: c.A}, amount)
	}
	return mix(c, color.NRGBA{R: 0, G: 0, B: 0, A: c.A}, -amount)
}

// mix 按 t 线性混合两个颜色。
func mix(a, b color.NRGBA, t float32) color.NRGBA {
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	return color.NRGBA{
		R: uint8(float32(a.R)*(1-t) + float32(b.R)*t),
		G: uint8(float32(a.G)*(1-t) + float32(b.G)*t),
		B: uint8(float32(a.B)*(1-t) + float32(b.B)*t),
		A: a.A,
	}
}
