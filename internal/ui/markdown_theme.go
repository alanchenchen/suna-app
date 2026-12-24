package ui

import (
	"github.com/egoist/mygo/ui/markdown"
)

// 助手回复的 Markdown 视觉主题：只改样式，不引入新解析或延迟。
//
// 标题、表格、代码块、行内代码、引用这些回复里最常见的块，都借助
// markdown.Theme 的字段做一次整体升级；未设置的字段由 MyGo 按窗口主题
// 补齐，因此浅色/深色与默认排版仍一致。
func assistantMarkdownTheme(theme Theme) *markdown.Theme {
	headings := [6]markdown.HeadingStyle{}
	headings[0].Rule, headings[1].Rule = true, true
	return &markdown.Theme{
		LineHeight:          bodyLineHeight,
		BlockSpacing:        0.9,
		StrongWeight:        650,
		LinkWeight:          500,
		Rule:                nrgba(blend(theme.Border, theme.Accent, 0.25)),
		Code:                nrgba(theme.Text),
		CodeBackground:      nrgba(withAlpha(theme.Accent, 0x14)),
		CodeBlockBackground: nrgba(theme.SurfaceRaised),
		CodeBlockBorder:     nrgba(theme.Border),
		CodeBlockRadius:     12,
		CodeBlockPadding:    0.9,
		TableStripe:         nrgba(withAlpha(theme.Text, 0x05)),
		TableHeader:         nrgba(withAlpha(theme.Text, 0x08)),
		TableBorder:         nrgba(theme.Border),
		TableCellPadding:    [2]float32{0.7, 0.45},
		QuoteBar:            nrgba(theme.Accent),
		QuoteText:           nrgba(theme.TextMuted),
		QuoteBarWidth:       3,
		Headings:            headings,
	}
}
