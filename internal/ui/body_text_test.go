package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// 用户消息与助手正文必须同行高：两套行高在同一屏里读起来像两种字体。
func TestBodyTextSharesLineHeight(t *testing.T) {
	theme := LightTheme()
	const text = "这是一行用来测量行高的中文正文内容，长度足够占满一行但不会换行。"

	lineHeight := func(body func(c *ui.Context)) float32 {
		tester := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(mygoTheme(theme))
			ui.Column(c).Fill().Background(nrgba(theme.Background)).Padding(20).Children(func() {
				body(c)
			})
		}, 900, 200)
		tester.SetLocale("zh-Hans")
		tester.Frame()
		var top, bottom float32 = 1e9, 0
		for _, node := range tester.AccessAll() {
			if node.Bounds.W <= 0 || node.Bounds.H <= 0 {
				continue
			}
			top = min(top, node.Bounds.Y)
			bottom = max(bottom, node.Bounds.Y+node.Bounds.H)
		}
		return bottom - top
	}

	user := lineHeight(func(c *ui.Context) {
		ui.Text(c, text).FontSize(bodyFontSize).TextColor(nrgba(theme.Text)).LineHeight(bodyLineHeight)
	})
	// 用视图自己的 markdown 选项，确保测的是真实配置。
	view := NewTimelineView()
	assistant := lineHeight(func(c *ui.Context) {
		markdown.View(c, text, &view.md)
	})
	if user != assistant {
		t.Fatalf("line heights differ: user %.1f, assistant %.1f", user, assistant)
	}
}
