package ui

import (
	"math/rand"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 状态行图形：一只冒热气的茶杯（暖茶歇主题，贴合品牌暖白与品牌紫）。
//
// 全程只有同一个主体（杯身、杯口、杯柄、茶包、蒸汽、糖粒），阶段只改变连续
// 参数，切换时对参数做缓动插值，所以看到的是同一只杯子在“慢慢冒汽 / 热起来 /
// 泡茶包 / 加糖”的变化，而不是换一套图标；全部矢量绘制。
const (
	statusGlyphSize = 24
	// statusGlyphFrame 是静止帧的重绘间隔；用 Painter.After 而不是持续
	// AnimationFrame：只在图形变化时重画，静止的窗口不必每帧工作。
	statusGlyphFrame = 40 * time.Millisecond
	// statusFlavorEvery 是同一阶段里趣味文案轮换的间隔。
	// 4 秒：足够读完一句，又不至于让等待显得漫长。
	statusFlavorEvery = 4 * time.Second
	// statusFlavorPulseTime 是文案换句时图形脉冲的时长。
	statusFlavorPulseTime = 280 * time.Millisecond
	// cupTransition 是阶段切换时茶杯参数过渡的时长；中途切换也连续，
	// 因为新的起点取当下已插值的参数。
	cupTransition = 260 * time.Millisecond
	// cupFrame 是过渡与脉冲期间的重绘间隔（约 60fps）。
	cupFrame = 16 * time.Millisecond
	// statusDoneLinger 是完成后“茶泡好了”状态行停留的时长；过后恢复安静。
	statusDoneLinger = 6 * time.Second
)

// uiStageDone 是任务完成后的短暂收尾状态，不是 protocol 的阶段，只用于状态行展示。
const uiStageDone timeline.Stage = "done"

// 茶杯各子动画的周期。
const (
	cupPeriodSteam  = 1500 * time.Millisecond
	cupPeriodDip    = 1100 * time.Millisecond
	cupPeriodSquash = 900 * time.Millisecond
	cupPeriodSugar  = 1200 * time.Millisecond
	cupPeriodBob    = 2100 * time.Millisecond
	cupPeriodTilt   = 900 * time.Millisecond
)

// cupParams 是茶杯的状态参数，全部连续可插值。
type cupParams struct {
	steam  float32 // 蒸汽浓度
	dip    float32 // 茶包可见度
	sugar  float32 // 糖粒可见度
	tilt   float32 // 杯身摇晃（0..1）
	squash float32 // 杯身压扁呼吸（0..1）
	glow   float32 // 光晕强度（0..1）
}

func cupTarget(stage timeline.Stage) cupParams {
	p := cupParams{steam: 0.35, glow: 0.4}
	switch stage {
	case timeline.StageWaitingModel:
		// 刚倒上：一小缕薄汽，杯口微暖。
		p.steam, p.glow = 0.22, 0.32
	case timeline.StageReasoning:
		// 慢泡：中汽，茶包轻晃。
		p.steam, p.dip, p.glow = 0.6, 0.7, 0.5
	case timeline.StageReplying:
		// 冒热气：蒸汽最足，连续上升。
		p.steam, p.dip, p.glow = 1.0, 0.4, 0.55
	case timeline.StageTool:
		// 热茶忙起来：蒸汽猛、杯身轻摇。
		p.steam, p.tilt, p.glow = 0.85, 1, 0.85
	case timeline.StageWaitingAfterTool:
		// 搅一搅：茶包浸得最勤。
		p.steam, p.dip, p.glow = 0.5, 1, 0.5
	case timeline.StageCompact:
		// 压一压：杯身压扁再回弹，蒸汽收细。
		p.steam, p.squash, p.glow = 0.25, 1, 0.35
	case timeline.StageSkill:
		// 撒糖：糖粒落进杯里。
		p.steam, p.sugar, p.dip, p.glow = 0.35, 1, 0.3, 0.5
	case timeline.StageCancelling:
		// 放凉：蒸汽渐弱。
		p.steam, p.glow = 0.06, 0.15
	case uiStageDone:
		// 茶泡好了：余温还在，轻轻冒一缕汽。
		p.steam, p.dip, p.sugar, p.glow = 0.18, 0.35, 0.25, 0.55
	}
	return p
}

func cupLerp(a, b cupParams, t float32) cupParams {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return cupParams{
		steam:  a.steam + (b.steam-a.steam)*t,
		dip:    a.dip + (b.dip-a.dip)*t,
		sugar:  a.sugar + (b.sugar-a.sugar)*t,
		tilt:   a.tilt + (b.tilt-a.tilt)*t,
		squash: a.squash + (b.squash-a.squash)*t,
		glow:   a.glow + (b.glow-a.glow)*t,
	}
}

// cupAnim 是一次阶段切换的起点、终点与开始时间；只在构建帧里写，
// 绘制帧只读，多次 Draw 结果一致。
type cupAnim struct {
	from, to cupParams
	start    time.Time
}

func (a cupAnim) at(now time.Time) cupParams {
	t := float32(0)
	if d := now.Sub(a.start); d > 0 {
		t = float32(d) / float32(cupTransition)
	}
	if t >= 1 {
		return a.to
	}
	// ease-out cubic：起步快、落位柔。
	u := 1 - t
	t = 1 - u*u*u
	return cupLerp(a.from, a.to, t)
}

// statusGlyph 是状态行左侧的进度图形。RoleProgress 与标签保持和原
// Spinner 一致，屏幕阅读器与测试都能定位到它。
//
// 元素不带 Key、不换节点：阶段变化只改参数，因此是同一只杯子连续变形。
func statusGlyph(c *ui.Context, theme Theme, stage timeline.Stage, label string, pulse float32) ui.Element {
	box := ui.Box(c).Size(statusGlyphSize, statusGlyphSize).Shrink(0).
		Role(ui.RoleProgress).Label(label)
	now := c.Now()
	target := cupTarget(stage)
	anim := ui.Local(box, "cup-anim", func() cupAnim {
		return cupAnim{from: target, to: target, start: now}
	})
	if anim.to != target {
		// 从当下已显示（含插值中）的参数起步，中途换阶段也不跳。
		cur := anim.at(now)
		*anim = cupAnim{from: cur, to: target, start: now}
	}
	reduced := c.Preferences().ReduceMotion
	if reduced {
		*anim = cupAnim{from: target, to: target, start: now}
	}
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		drawNow := p.Now()
		if reduced {
			// 减少动态：直接画目标姿态的静帧，不排帧。
			drawActivityHalo(p, r, theme, target.glow)
			drawCup(p, r, theme, target, drawNow, 0)
			return
		}
		ps := anim.at(drawNow)
		if drawNow.Sub(anim.start) < cupTransition || pulse > 0 {
			p.After(cupFrame)
		} else {
			p.After(statusGlyphFrame)
		}
		drawActivityHalo(p, r, theme, ps.glow)
		drawCup(p, r, theme, ps, drawNow, pulse)
	})
	return box
}

// drawActivityHalo 在图形背后铺一层极淡的 accent 光晕，强度跟随热度，
// 画面层次更明确；不占布局。
func drawActivityHalo(p *ui.Painter, r ui.Rect, theme Theme, glow float32) {
	pad := 10 * r.W / statusGlyphSize
	box := ui.Rect{X: r.X - pad, Y: r.Y - pad, W: r.W + 2*pad, H: r.H + 2*pad}
	inner := uint8(0x16 + 0x1A*clamp01(glow))
	mid := uint8(0x08 + 0x0E*clamp01(glow))
	p.FillRadialGradient(box, ui.RadialGradient{
		Radius: r.W * 0.95,
		Stops: []ui.GradientStop{
			{Color: nrgba(withAlpha(theme.Accent, inner)), At: 0},
			{Color: nrgba(withAlpha(theme.Accent, mid)), At: 0.45},
			{Color: nrgba(withAlpha(theme.Accent, 0x00)), At: 1},
		},
	}, r.W)
}

func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// runStage 取观察到的 stage；快照可能只有 phase。
func runStage(run *timeline.Run) timeline.Stage {
	if run == nil {
		return ""
	}
	if run.Stage != "" {
		return run.Stage
	}
	switch run.Phase {
	case protocol.AgentRunPhaseModel:
		return timeline.StageWaitingModel
	case protocol.AgentRunPhaseTool:
		return timeline.StageTool
	case protocol.AgentRunPhaseGuard:
		return timeline.StageGuard
	case protocol.AgentRunPhaseAsk:
		return timeline.StageAsk
	case protocol.AgentRunPhaseCompact:
		return timeline.StageCompact
	case protocol.AgentRunPhaseSkill:
		return timeline.StageSkill
	}
	return ""
}

// glyphPhase 把当前时刻折成 0..1 的周期进度。
func glyphPhase(now time.Time, period time.Duration) float32 {
	if period <= 0 {
		return 0
	}
	ns := int64(period)
	v := now.UnixNano() % ns
	if v < 0 {
		v += ns
	}
	return float32(v) / float32(ns)
}

// stageFlavors 返回某阶段轮换的三句趣味补充文案；未知阶段没有。
//
// 只做气氛补充，不改变主标签：屏幕阅读器与占位时间仍由主标签承担。
func stageFlavors(msg locales.Messages, stage timeline.Stage) [6]string {
	pick := func(f func(string) string) [6]string {
		return [6]string{f("0"), f("1"), f("2"), f("3"), f("4"), f("5")}
	}
	switch stage {
	case timeline.StageWaitingModel:
		return pick(msg.FlavorPreparing)
	case timeline.StageReasoning:
		return pick(msg.FlavorThinking)
	case timeline.StageReplying:
		return pick(msg.FlavorReplying)
	case timeline.StageTool:
		return pick(msg.FlavorExecuting)
	case timeline.StageWaitingAfterTool:
		return pick(msg.FlavorAfterTool)
	case timeline.StageCompact:
		return pick(msg.FlavorCompacting)
	case timeline.StageSkill:
		return pick(msg.FlavorLoadingSkill)
	case timeline.StageCancelling:
		return pick(msg.FlavorCancelling)
	case uiStageDone:
		return pick(msg.FlavorDone)
	}
	return [6]string{}
}

// flavorOrder 按阶段起点固定一个顺序（洗牌）：同一次阶段里每帧一致，
// 不同次进入同一阶段时顺序不同。
func flavorOrder(start time.Time, n int) []int {
	order := make([]int, n)
	for i := range order {
		order[i] = i
	}
	if n <= 1 || start.IsZero() {
		return order
	}
	r := rand.New(rand.NewSource(start.UnixNano()))
	r.Shuffle(n, func(i, j int) { order[i], order[j] = order[j], order[i] })
	return order
}

// rotatingFlavor 按起点轮换阶段文案；start 为零时固定第一句不轮换。
func rotatingFlavor(c *ui.Context, msg locales.Messages, stage timeline.Stage, start time.Time) string {
	phrases := stageFlavors(msg, stage)
	if phrases[0] == "" {
		return ""
	}
	if start.IsZero() {
		return phrases[0]
	}
	elapsed := c.Now().Sub(start)
	if elapsed < 0 {
		elapsed = 0
	}
	remaining := statusFlavorEvery - elapsed%statusFlavorEvery
	c.After(remaining)
	order := flavorOrder(start, len(phrases))
	cycle := flavorCycle(c.Now(), start)
	return phrases[order[cycle%len(phrases)]]
}

// flavorCycle 是阶段起点以来换句的次数。
func flavorCycle(now, start time.Time) int {
	if start.IsZero() {
		return 0
	}
	elapsed := now.Sub(start)
	if elapsed < 0 {
		return 0
	}
	return int(elapsed / statusFlavorEvery)
}

// flavorPulse 返回换句瞬间的图形脉冲（1→0）；无起点或 ReduceMotion 时为 0。
func flavorPulse(c *ui.Context, msg locales.Messages, stage timeline.Stage, start time.Time) float32 {
	if start.IsZero() || c.Preferences().ReduceMotion {
		return 0
	}
	if stageFlavors(msg, stage)[0] == "" {
		return 0
	}
	elapsed := c.Now().Sub(start)
	if elapsed < 0 {
		return 0
	}
	into := elapsed % statusFlavorEvery
	if into >= statusFlavorPulseTime {
		return 0
	}
	c.After(30 * time.Millisecond)
	p := 1 - float32(into)/float32(statusFlavorPulseTime)
	return p * p
}

func statusFlavor(c *ui.Context, msg locales.Messages, stage timeline.Stage, run *timeline.Run) string {
	if run == nil {
		return ""
	}
	return rotatingFlavor(c, msg, stage, run.StageStartedAt)
}
