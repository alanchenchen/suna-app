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
	// PetIdle 空闲：眨眼，偶尔东张西望。
	PetIdle PetState = iota
	// PetWorking 运行中：呼吸与轻微起伏。
	PetWorking
	// PetThinking 思考中：两眼交替缩放。
	PetThinking
	// PetHappy 刚完成：几次逐渐减弱的弹跳，随后自动回到空闲。
	PetHappy
)

const (
	// petHappyDuration 是一次完成庆祝的总时长。到期自动回到空闲：
	// run 会一直停在 done，不设终点就会无限弹跳。
	petHappyDuration = 1400 * time.Millisecond
	// petBlinkPeriod 是眨眼间隔。约 3.6 秒一次接近人的自然频率；
	// 与状态周期解耦，运行中也会眨眼，否则看起来像卡住的图标。
	petBlinkPeriod = 3600 * time.Millisecond
	// petBlinkSpan 是一次眨眼的时长，短到不打断阅读。
	petBlinkSpan = 220 * time.Millisecond
	// petDetailMinSize 是启用位移与渐变的尺寸下限。
	// 低于它时几像素的位移读起来像抖动而不是生命，渐变也会糊成一块脏色；
	// 此时只用颜色与眨眼表达状态。
	petDetailMinSize float32 = 40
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
	// blinkBase 是眨眼周期的起点，与状态无关：切换状态不能让眨眼重新计时，
	// 否则连续切换时眨眼会被一直推迟。
	blinkBase time.Time
	phase     float32
	// blink 是眨眼进度（0 = 睁眼，1 = 闭眼），由当前时刻推导。
	blink float32
}

func NewPet(size float32) *Pet {
	now := time.Now()
	return &Pet{size: size, startedAt: now, blinkBase: now}
}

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

func (p *Pet) State() PetState { return p.state }

// setStatusState 根据当前帧的时钟切换表情并推进两者的动画；
// 隐藏窗口或不处于前台时不排帧，ReduceMotion 下也不动。
func (p *Pet) setStatusState(c *ui.Context, state PetState) {
	if p.state != state {
		p.SetState(state)
	}
	if c.Preferences().ReduceMotion || c.WindowHidden() || !c.WindowActive() {
		p.blink = 0
		return
	}
	p.Advance(c.Now())
	if delay := p.nextFrame(c.Now()); delay > 0 {
		c.After(delay)
	}
}

// Advance 按当前时间推进动画相位，并在庆祝结束后自动回到空闲。
func (p *Pet) Advance(now time.Time) {
	// 完成庆祝是一次性的：run 停在 done 时不再无限弹跳。
	if p.state == PetHappy && now.Sub(p.startedAt) >= petHappyDuration {
		p.state, p.startedAt, p.phase = PetIdle, now, 0
	}
	if period := p.period(); period > 0 {
		elapsed := max(0, now.Sub(p.startedAt))
		p.phase = float32(elapsed%period) / float32(period)
	} else {
		p.phase = 0
	}
	p.blink = p.blinkAt(now)
}

// period 返回当前状态的动作周期；空闲没有周期性动作，返回 0。
func (p *Pet) period() time.Duration {
	switch p.state {
	case PetWorking:
		return 1400 * time.Millisecond
	case PetThinking:
		return 1000 * time.Millisecond
	case PetHappy:
		return petHappyDuration
	}
	return 0
}

// nextFrame 返回下一次需要重绘的延迟；0 表示当前不需要动画。
//
// 取状态动作与眨眼两者中更早的一个；窗口隐藏、不在前台或开启
// Reduce Motion 时由调用方跳过。
func (p *Pet) nextFrame(now time.Time) time.Duration {
	var delay time.Duration
	if period := p.period(); period > 0 {
		elapsed := max(0, now.Sub(p.startedAt)) % period
		delay = min(60*time.Millisecond, period-elapsed)
	}
	if blink := p.nextBlinkFrame(now); blink > 0 && (delay == 0 || blink < delay) {
		delay = blink
	}
	return delay
}

func (p *Pet) nextBlinkFrame(now time.Time) time.Duration {
	if p.state == PetHappy {
		// 庆祝期间眼睛已经眯起来，不再眨眼。
		return 0
	}
	elapsed := max(0, now.Sub(p.blinkBase)) % petBlinkPeriod
	start := petBlinkPeriod - petBlinkSpan
	if elapsed < start {
		return start - elapsed
	}
	return min(40*time.Millisecond, petBlinkPeriod-elapsed)
}

// 眨眼与状态周期解耦：运行中也会眨眼，否则小尺寸下只剩颜色变化，
// 看起来像一张静止的图。
func (p *Pet) blinkAt(now time.Time) float32 {
	if p.state == PetHappy {
		return 0
	}
	elapsed := max(0, now.Sub(p.blinkBase)) % petBlinkPeriod
	start := petBlinkPeriod - petBlinkSpan
	if elapsed < start {
		return 0
	}
	t := float32(elapsed-start) / float32(petBlinkSpan)
	// 三角波 0→1→0：闭合再睁开，不是突然消失。
	return (1 - abs(2*t-1)) * 0.85
}

// 位移作用在外层容器上（见 View），否则会被居中布局吃掉。
func (p *Pet) bob() float32 {
	// 小尺寸不位移：标题栏里几像素的上下抖动读起来像渲染故障。
	if p.size < petDetailMinSize {
		return 0
	}
	switch p.state {
	case PetWorking:
		// 正弦波：一个周期内上下各一次。幅度取身高的 4%：
		// 1.5% 在 26px 标题栏里不到 1px，看不出在动。
		return float32(sinTau(p.phase)) * p.size * 0.04
	case PetHappy:
		return p.happyBob()
	}
	return 0
}

// 只跳一次显得敷衍，一直跳像卡住；递减的三次既有情绪又自然收尾。
func (p *Pet) happyBob() float32 {
	t := p.phase
	if t < 0 || t >= 1 {
		return 0
	}
	// |sin(3πt)| 在 0..1 内给出三个峰；线性衰减让后两次越来越轻。
	decay := 1 - t
	return float32(math.Abs(math.Sin(3*math.Pi*float64(t)))) * p.size * 0.10 * decay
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

func sinTau(phase float32) float64 {
	return math.Sin(2 * math.Pi * float64(phase))
}

func (p *Pet) View(c *ui.Context, theme Theme) {
	size := p.size

	var body ui.Element
	if size >= petDetailMinSize {
		from, to := p.gradient(theme)
		body = ui.Box(c).Size(size, size).Radius(size*0.30).
			Gradient(nrgba(from), nrgba(to), 145).
			// 顶部内高光：让圆角矩形有体积感，而不是一块死色。
			InsetShadow(0, 1, 2, 0, nrgba(color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x30}))
	} else {
		// 小尺寸下渐变会失效，只剩内阴影的白色高光，看起来像一块脏色。
		// 改用纯品牌色：状态靠眼睛形状与动作表达，不靠变色。
		// 同一只宠物在不同状态下换颜色会显得像两个不同的东西。
		body = ui.Box(c).Size(size, size).Radius(size * 0.30).
			Background(nrgba(theme.Accent))
	}

	// 眼睛尺寸：小尺寸下圆角会把 4px 的眼睛抗锯齿成一团糊，
	// 因此用「更方的形状 + 更大的相对尺寸」保证清晰：
	// 半径只取宽度的 35%，且最小 5px。
	eyeW := max(size*0.16, 5)
	openH := max(size*0.21, 5)
	eyeH := p.eyeHeight()
	gap := max(size*0.22, 5)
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
							// 开心时眼睛压扁成弯条，不跟随眨眼高度。
							eye.Size(eyeW*1.15, openH*0.42)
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

// 26px 标题栏里没有渐变、位移也读不出来，眼睛形状是唯一能表达状态的信号：
// 运行中轻微“呼吸”地变窄，思考时眯起，完成时压成笑眼。
func (p *Pet) eyeHeight() float32 {
	open := max(p.size*0.21, 5)
	h := open * (1 - p.blink*0.85)
	switch p.state {
	case PetWorking:
		// 0.55..1.0 的呼吸：34px 下约 3.2px 变化，能在像素上读出来。
		// 幅度再小就会被抗锯齿抹平，看起来和空闲一样。
		pulse := float32(0.5 + 0.5*sinTau(p.phase))
		h *= 0.55 + 0.45*pulse
	case PetThinking:
		// 眯眼：像人在专注思考。错位在 26px 下不足 1px，靠它区分不出来。
		h *= 0.55
	case PetHappy:
		// 笑眼：压成弯条。
		h = open * 0.42
	}
	return max(h, 1.5)
}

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

// 所有状态共用品牌色：变色会让同一只宠物看起来像不同的东西，
// 状态改由眼睛形状与动作表达。
func (p *Pet) solid(theme Theme) color.NRGBA { return theme.Accent }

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
