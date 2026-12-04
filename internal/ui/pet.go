package ui

import (
	"image/color"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// PetState 是宠物的表情状态，来自 App 的 run 状态。
type PetState uint8

const (
	// PetIdle 空闲：眨眼与偶尔东张西望。
	PetIdle PetState = iota
	// PetWorking 运行中：呼吸与轻微起伏。
	PetWorking
	// PetThinking 思考中：两眼交替缩放。
	PetThinking
	// PetHappy 刚完成：弯眼与弹跳。
	PetHappy
)

// Pet 是 Suna 的品牌形象与状态指示器。
//
// 造型沿用 TUI 的纯色矩形机器人（internal/tui/pet.go）：圆角矩形身体 +
// 一对眼睛，无嘴无边框。TUI 受字符格限制只能用方块字符，这里用矢量绘制，
// 因此眼睛是真圆角矩形、身体有渐变与高光、可以任意缩放。
//
// 动效全部由 Go 驱动：MyGo 的 SVG 不支持 animate 元素，且表情需要实时跟随
// run 状态变化，所以不打包 SVG 动画。
type Pet struct {
	state     PetState
	size      float32
	startedAt time.Time
	phase     float32
	// blink 是眨眼进度（0 = 睁眼，1 = 闭眼），由相位推导。
	blink float32
}

// NewPet 创建一个宠物，默认空闲态。
func NewPet(size float32) *Pet {
	return &Pet{size: size, startedAt: time.Now()}
}

// SetSize 调整身体边长。
func (p *Pet) SetSize(size float32) { p.size = size }

// SetState 切换表情；状态变化时重置相位，避免动效跳变。
func (p *Pet) SetState(state PetState) {
	if p.state == state {
		return
	}
	p.state = state
	p.startedAt = time.Now()
	p.phase, p.blink = 0, 0
}

// State 返回当前表情。
func (p *Pet) State() PetState { return p.state }

// Advance 按当前时间推进动画相位（0..1 循环）。
func (p *Pet) Advance(now time.Time) {
	period := p.period()
	if period <= 0 {
		return
	}
	elapsed := max(0, now.Sub(p.startedAt))
	// period 已是 time.Duration（纳秒），不能再乘 time.Millisecond。
	p.phase = float32(elapsed%period) / float32(period)
	p.blink = p.blinkAmount()
}

// period 返回当前状态的动画周期。
func (p *Pet) period() time.Duration {
	switch p.state {
	case PetWorking:
		return 1400 * time.Millisecond
	case PetThinking:
		return 1000 * time.Millisecond
	case PetHappy:
		return 700 * time.Millisecond
	}
	return 4200 * time.Millisecond
}

const petBlinkStart = 0.93

// nextFrame 返回下一次需要重绘的延迟；0 表示当前状态不需要动画。
//
// 空闲只在眨眼窗口内排帧，其余状态按各自周期排帧；
// 窗口隐藏、不在前台或开启 Reduce Motion 时由调用方跳过。
func (p *Pet) nextFrame(now time.Time) time.Duration {
	period := p.period()
	if period <= 0 {
		return 0
	}
	elapsed := max(0, now.Sub(p.startedAt)) % period
	if p.state != PetIdle {
		// 活跃状态按固定帧率推进，保证位移与缩放连续。
		return min(60*time.Millisecond, period-elapsed)
	}
	start := time.Duration(float64(period) * petBlinkStart)
	if elapsed < start {
		return start - elapsed
	}
	return min(60*time.Millisecond, period-elapsed)
}

// blinkAmount 返回当前眨眼程度（0 = 睁眼，1 = 完全闭合）。
//
// 眨眼只在空闲时发生，且集中在周期末尾很短的一段，模拟自然的偶发眨眼。
func (p *Pet) blinkAmount() float32 {
	if p.state != PetIdle {
		return 0
	}
	const start = petBlinkStart
	if p.phase < start {
		return 0
	}
	// 把 0.93..1 映射成 0..1..0 的三角波，保留 30% 高度：
	// 完全压到零看起来像闭眼死掉，不是自然眨眼。
	t := (p.phase - start) / (1 - start)
	return (1 - abs(2*t-1)) * 0.7
}

// bob 返回当前状态的身体位移（DIP）。
//
// 运行中轻微上下浮动，完成时弹跳一下；其他状态不动。
// 位移作用在外层容器上（见 View），否则会被居中布局吃掉。
func (p *Pet) bob() float32 {
	switch p.state {
	case PetWorking:
		// 正弦波：一个周期内上下各一次。幅度取身高的 4%：
		// 1.5% 在 26px 标题栏里不到 1px，看不出在动。
		return float32(sinTau(p.phase)) * p.size * 0.04
	case PetHappy:
		// 一次弹跳：前半个周期向上，随后回落。
		if p.phase >= 0.5 {
			return 0
		}
		return float32(sinTau(p.phase*2)) * p.size * 0.12
	}
	return 0
}

// eyeOffset 返回单只眼睛的垂直偏移（DIP）；思考时两眼轻微错位，
// 像在打量而不是眨眼。
func (p *Pet) eyeOffset(index int) float32 {
	if p.state != PetThinking {
		return 0
	}
	phase := p.phase
	if index == 1 {
		phase = float32(1) - phase
	}
	return float32(sinTau(phase)) * p.size * 0.035
}

// sinTau 返回 sin(2π·phase)，phase 取 0..1。
func sinTau(phase float32) float64 {
	return math.Sin(2 * math.Pi * float64(phase))
}

// View 绘制宠物。
func (p *Pet) View(c *ui.Context, theme Theme) {
	size := p.size
	from, to := p.gradient(theme)

	// 小尺寸（标题栏 26px）下渐变会失效，只剩内阴影的白色高光，
	// 看起来像一块脏色。低于阈值时用纯色，保证任何尺寸都清晰。
	const gradientMinSize float32 = 40

	var body ui.Element
	if size >= gradientMinSize {
		body = ui.Box(c).Size(size, size).Radius(size*0.30).
			Gradient(nrgba(from), nrgba(to), 145).
			// 顶部内高光：让圆角矩形有体积感，而不是一块死色。
			InsetShadow(0, 1, 2, 0, nrgba(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x30}))
	} else {
		body = ui.Box(c).Size(size, size).Radius(size * 0.30).
			Background(nrgba(from))
	}

	// 眼睛尺寸：小尺寸下圆角会把 4px 的眼睛抗锯齿成一团糊，
	// 因此用「更方的形状 + 更大的相对尺寸」保证清晰：
	// 半径只取宽度的 35%，且最小 5px。
	eyeW := size * 0.16
	eyeH := size * 0.21 * (1 - p.blink*0.88)
	gap := size * 0.22
	const minEye float32 = 5
	if eyeW < minEye {
		eyeW = minEye
	}
	if eyeH < minEye {
		eyeH = minEye
	}
	if gap < minEye {
		gap = minEye
	}
	eyeRadius := eyeW * 0.35
	eyeColor := nrgba(withAlpha(theme.Background, 0xFF))

	// 位移用 Translate 而不是 MarginTop：MarginTop 会改变布局高度，
	// 把下面的文案一起推着动。Translate 只移动绘制，布局尺寸不变。
	body.Translate(0, -p.bob())
	// Shrink(0) 防止外层 Column 在 AlignItems(Center) 的父级里被拉伸：
	// 被拉伸时宠物会多占高度，把下面的文案推远。
	// 外层不要 Size：Column 的 Size 是内容区，加上子元素后总高会翻倍。
	// 用 Shrink(0) 让容器贴着 body 的实际尺寸。
	ui.Column(c).Shrink(0).Children(func() {
		body.Children(func() {
			// 眼睛层用 Size 而不是 Fill：Fill 会按百分比再撑一倍高度，
			// 让宠物实际占位变成 size 的两倍。
			ui.Column(c).Size(size, size).Center().Children(func() {
				ui.Row(c).Gap(gap).AlignItems(ui.Center).Children(func() {
					for i := 0; i < 2; i++ {
						eye := ui.Box(c).Size(eyeW, eyeH).Radius(eyeRadius).Background(eyeColor)
						if p.state == PetHappy {
							// 开心时眼睛压扁成弯条。
							eye.Size(eyeW*1.15, eyeH*0.42)
						} else {
							// 思考时两眼轻微上下错位，像在打量。
							eye.Translate(0, p.eyeOffset(i))
						}
					}
				})
			})
		})
	})
}

// gradient 返回当前状态的身体渐变色。
func (p *Pet) gradient(theme Theme) (from, to color.NRGBA) {
	switch p.state {
	case PetWorking:
		return theme.Accent, blend(theme.Accent, theme.Success, 0.55)
	case PetThinking:
		return theme.Accent, blend(theme.Accent, theme.Danger, 0.45)
	case PetHappy:
		// 完成态用品牌色到绿的过渡，而不是纯绿：保持整体调性，
		// 只让色调往“完成”方向偏一点。
		return theme.Accent, blend(theme.Accent, theme.Success, 0.7)
	}
	// 空闲：品牌紫到淡蓝紫，最接近 TUI 的观感。
	return theme.Accent, blend(theme.Accent, hex("#A7C1FA"), 0.75)
}

// abs 返回绝对值。
func abs(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

// nrgba 把 color.NRGBA 转成 MyGo 的 ui.Color。
func nrgba(c color.NRGBA) ui.Color {
	return ui.RGBA(c.R, c.G, c.B, float32(c.A)/255)
}
