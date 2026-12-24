package ui

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// diff、patch 围栏的渲染：在默认高亮之上按行铺底色与左侧状态条，
// 顶部给增删统计。只识别统一 diff 的行前缀；不像 diff 的内容回退默认代码块。
func (v *TimelineView) diffCodeBlock(c *ui.Context, b *markdown.CodeBlockView) {
	theme := v.theme
	lines := diffLines(b.Code())
	added, removed, recognized := diffStats(lines)
	if !recognized {
		markdown.DefaultCodeBlock(c, b)
		return
	}
	box := ui.Column(c).Direction(ui.LeftToRight).
		Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border)).Radius(12).AlignSelf(ui.Stretch).Clip()
	box.Role(ui.RoleGroup).Label("Code, " + b.Language)
	box.Children(func() {
		head := ui.Row(c).AlignItems(ui.Center).Gap(8).Padding(4, 8, 3, 9)
		head.Children(func() {
			ui.Text(c, "Diff").FontSize(11).TextColor(nrgba(theme.TextMuted)).Unselectable()
			if added > 0 {
				ui.Text(c, "+"+itoaDiff(added)).FontSize(hintFontSize).
					TextColor(nrgba(mix(theme.Text, theme.Success, 0.7))).Padding(0, 3).Radius(3).
					Background(nrgba(mix(theme.Surface, theme.Success, 0.14)))
			}
			if removed > 0 {
				ui.Text(c, "−"+itoaDiff(removed)).FontSize(hintFontSize).
					TextColor(nrgba(mix(theme.Text, theme.Danger, 0.7))).Padding(0, 3).Radius(3).
					Background(nrgba(mix(theme.Surface, theme.Danger, 0.14)))
			}
			ui.Spacer(c)
			b.CopyButton(c)
		})
		var outer ui.Element
		if v.md.WrapCode {
			outer = ui.Column(c)
		} else {
			outer = ui.ScrollHorizontal(c)
		}
		outer.Direction(ui.LeftToRight).AlignSelf(ui.Stretch).
			Font("monospace").FontSize(metaFontSize).LineHeight(1.45).TabSize(4)
		outer.Children(func() {
			col := ui.Column(c).Padding(3, 0, 8, 8)
			if !v.md.WrapCode {
				col.Shrink(0)
			}
			col.Children(func() {
				for _, line := range lines {
					diffLineRow(c, theme, line)
				}
			})
		})
	})
}

func itoaDiff(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// diffLines 按行拆代码；末尾换行不产生空行。
func diffLines(code string) []string {
	code = strings.TrimSuffix(code, "\n")
	if code == "" {
		return nil
	}
	return strings.Split(code, "\n")
}

// diffStats 数新增/删除行，并报告内容是否像统一 diff。
func diffStats(lines []string) (added, removed int, recognized bool) {
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"), strings.HasPrefix(line, "diff --git "),
			strings.HasPrefix(line, "*** Begin Patch"), strings.HasPrefix(line, "*** "),
			strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"):
			recognized = true
		case strings.HasPrefix(line, "+"):
			recognized = true
			added++
		case strings.HasPrefix(line, "-"):
			recognized = true
			removed++
		}
	}
	return added, removed, recognized
}

type diffKind uint8

const (
	diffContext diffKind = iota
	diffAdded
	diffRemoved
	diffHunk
	diffMeta
)

func classifyDiffLine(line string) diffKind {
	switch {
	case strings.HasPrefix(line, "@@"), strings.HasPrefix(line, "*** Begin Patch"):
		return diffHunk
	case strings.HasPrefix(line, "diff --git "), strings.HasPrefix(line, "index "),
		strings.HasPrefix(line, "new file"), strings.HasPrefix(line, "deleted file"),
		strings.HasPrefix(line, "similarity"), strings.HasPrefix(line, "rename "),
		strings.HasPrefix(line, "old mode"), strings.HasPrefix(line, "new mode"),
		strings.HasPrefix(line, "+++"), strings.HasPrefix(line, "---"),
		strings.HasPrefix(line, "*** "), strings.HasPrefix(line, `\`):
		return diffMeta
	case strings.HasPrefix(line, "+"):
		return diffAdded
	case strings.HasPrefix(line, "-"):
		return diffRemoved
	}
	return diffContext
}

// diffLineRow 画一行：行底色 + 左侧 2px 状态条；内容为单行等宽文本。
func diffLineRow(c *ui.Context, theme Theme, text string) {
	kind := classifyDiffLine(text)
	row := ui.Row(c).AlignSelf(ui.Stretch).AlignItems(ui.Center).Padding(1, 6, 1, 8).NoWrap().
		BorderWidth(0, 0, 0, 2)
	ink := theme.Text
	switch kind {
	case diffAdded:
		row.Background(nrgba(withAlpha(theme.Success, 0x22))).BorderColor(nrgba(theme.Success))
	case diffRemoved:
		row.Background(nrgba(withAlpha(theme.Danger, 0x22))).BorderColor(nrgba(theme.Danger))
	case diffHunk:
		row.Background(nrgba(withAlpha(theme.Accent, 0x14))).BorderColor(nrgba(withAlpha(theme.Accent, 0x90)))
		ink = theme.TextMuted
	case diffMeta:
		row.BorderColor(nrgba(withAlpha(theme.Border, 0xFF)))
		ink = theme.TextMuted
	default:
		row.BorderColor(nrgba(withAlpha(theme.Border, 0x00)))
	}
	if strings.TrimSpace(text) == "" {
		text = " "
	}
	row.Children(func() {
		ui.Text(c, text).Font("monospace").FontSize(metaFontSize).TextColor(nrgba(ink)).NoWrap()
	})
}

// 动效时长集中于此，和现有 140–160ms 的节奏保持一致。
var (
	replyTailTransition = ui.ElementTransition{
		Enter: &ui.Motion{Y: 3, Opacity: 0}, Duration: 160 * time.Millisecond, Ease: ui.EaseOut,
	}
	chipTransition = ui.ElementTransition{
		Enter: &ui.Motion{Scale: 0.92, Opacity: 0}, Exit: &ui.Motion{Scale: 0.92, Opacity: 0},
		Duration: 150 * time.Millisecond, ExitDuration: 120 * time.Millisecond, Ease: ui.EaseOut,
	}
)

// 运行中状态图形的呼吸节拍：25fps 重画足够柔顺，不用每帧刷新。
const (
	pulseStep   = 40 * time.Millisecond
	pulsePeriod = 1100 * time.Millisecond
)

// pulseAlpha 返回运行中状态图形的透明度：0.55..1 的呼吸，并安排下一次
// 重画。ReduceMotion 或非运行态时恒为满值，不排帧。
func pulseAlpha(p *ui.Painter, pulse bool) uint8 {
	if !pulse || p.Preferences().ReduceMotion {
		return 255
	}
	t := float64(p.Now().UnixNano()%int64(pulsePeriod)) / float64(pulsePeriod)
	a := 0.55 + 0.45*(0.5+0.5*math.Cos(2*math.Pi*t))
	p.After(pulseStep)
	return uint8(a*255 + 0.5)
}
