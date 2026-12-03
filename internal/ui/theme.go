package ui

import "image/color"

// Theme 是 App 的配色。
//
// 设计取向：纸与墨的克制，但要有质感。层级靠排版、极淡的阴影与
// 精确的灰阶建立，不用气泡、卡片或粗边框。
type Theme struct {
	Dark bool

	// Background 填充窗口。
	Background color.NRGBA
	// Surface 是输入框、按钮等交互元素的底色。
	Surface color.NRGBA
	// SurfaceRaised 是浮起元素（输入框）的底色，比 Surface 更亮/更白。
	SurfaceRaised color.NRGBA
	// Border 是极淡的描边，只在必要时出现。
	Border color.NRGBA
	// BorderStrong 是元素获得焦点或需要强调时的描边。
	BorderStrong color.NRGBA
	// Text 是要读的正文；TextMuted 是用户消息、元信息与占位符。
	Text      color.NRGBA
	TextMuted color.NRGBA
	// TextFaint 是更弱的信息，如时间戳与折叠提示。
	TextFaint color.NRGBA
	// Accent 是品牌色与焦点色。
	Accent color.NRGBA
	// AccentSoft 是 accent 的低透明度版本，用于极淡的背景着色。
	AccentSoft color.NRGBA
	// Danger 只用于错误文字。
	Danger  color.NRGBA
	Success color.NRGBA
	// Shadow 是浮起元素的投影色。
	Shadow color.NRGBA
}

// LightTheme 是浅色主题：暖白纸面与墨黑文字。
func LightTheme() Theme {
	return Theme{
		Dark:          false,
		Background:    hex("#FAFAF8"),
		Surface:       hex("#F1F1ED"),
		SurfaceRaised: hex("#FFFFFF"),
		Border:        hex("#E8E8E2"),
		BorderStrong:  hex("#D4D4CC"),
		Text:          hex("#1C1C1A"),
		TextMuted:     hex("#7C7C74"),
		TextFaint:     hex("#A0A098"),
		Accent:        hex("#7C6BB8"),
		AccentSoft:    hex("#F0EDFA"),
		Danger:        hex("#C4553D"),
		Success:       hex("#5C8F4A"),
		Shadow:        color.NRGBA{R: 0x1C, G: 0x1C, B: 0x1A, A: 0x0E},
	}
}

// DarkTheme 是深色主题：墨面与浅灰文字。
func DarkTheme() Theme {
	return Theme{
		Dark:          true,
		Background:    hex("#141417"),
		Surface:       hex("#1E1E23"),
		SurfaceRaised: hex("#24242A"),
		Border:        hex("#2C2C33"),
		BorderStrong:  hex("#3A3A42"),
		Text:          hex("#EDEDE9"),
		TextMuted:     hex("#7C7C76"),
		TextFaint:     hex("#55554F"),
		Accent:        hex("#C3AEF5"),
		AccentSoft:    hex("#2A2536"),
		Danger:        hex("#E08A75"),
		Success:       hex("#8FBF6E"),
		Shadow:        color.NRGBA{R: 0, G: 0, B: 0, A: 0x40},
	}
}

// hex 把 "#rrggbb" 解析成不透明颜色。
func hex(s string) color.NRGBA {
	var r, g, b uint8
	if len(s) == 7 && s[0] == '#' {
		r = hexPair(s[1:3])
		g = hexPair(s[3:5])
		b = hexPair(s[5:7])
	}
	return color.NRGBA{R: r, G: g, B: b, A: 0xFF}
}

func hexPair(s string) uint8 {
	value := func(c byte) uint8 {
		switch {
		case c >= '0' && c <= '9':
			return c - '0'
		case c >= 'a' && c <= 'f':
			return c - 'a' + 10
		case c >= 'A' && c <= 'F':
			return c - 'A' + 10
		}
		return 0
	}
	return value(s[0])<<4 | value(s[1])
}

// withAlpha 返回同色但指定透明度。
func withAlpha(c color.NRGBA, a uint8) color.NRGBA {
	c.A = a
	return c
}

// blend 按 t 在两个颜色之间线性插值，用于平滑的颜色过渡。
func blend(a, b color.NRGBA, t float32) color.NRGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return color.NRGBA{
		R: uint8(float32(a.R)*(1-t) + float32(b.R)*t),
		G: uint8(float32(a.G)*(1-t) + float32(b.G)*t),
		B: uint8(float32(a.B)*(1-t) + float32(b.B)*t),
		A: uint8(float32(a.A)*(1-t) + float32(b.A)*t),
	}
}
