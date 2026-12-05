package ui

import (
	"fmt"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 资源列表必须限高内滚：几十个 Skill 不能把 MCP 和记忆推出屏幕。
//
// 用像素测量而不是访问树：访问树报告的是未裁剪的布局边界。
func TestSettingsResourceListIsBounded(t *testing.T) {
	theme := LightTheme()
	rows := make([]string, 40)
	for i := range rows {
		rows[i] = fmt.Sprintf("skill-%02d", i)
	}
	lastInkRow := func(bounded bool) int {
		tester := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Background(nrgba(theme.Background)).Padding(16).Children(func() {
				section := func() {
					ui.Column(c).FillWidth().Gap(6).Children(func() {
						for _, name := range rows {
							ui.Text(c, name).FontSize(metaFontSize).TextColor(ui.RGBA(0, 0, 0, 1))
						}
					})
				}
				if bounded {
					ui.Scroll(c).FillWidth().MaxHeight(settingsListMaxHeight).Scrollbars(true).
						Focusable().Label("Skills").Children(section)
					return
				}
				section()
			})
		}, 400, 900)
		tester.SetLocale("en")
		tester.Frame()
		img := tester.Image()
		b := img.Bounds()
		last := -1
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bl, _ := img.At(x, y).RGBA()
				if r>>8 < 100 && g>>8 < 100 && bl>>8 < 100 {
					last = y
					break
				}
			}
		}
		return last
	}

	unbounded := lastInkRow(false)
	bounded := lastInkRow(true)
	if bounded >= unbounded {
		t.Fatalf("bounded list is not shorter: %d vs %d", bounded, unbounded)
	}
	// 顶部 padding 16 + 限高 240，加上一点取整余量。
	if limit := 16 + int(settingsListMaxHeight) + 8; bounded > limit {
		t.Fatalf("bounded list reaches row %d, want within %d", bounded, limit)
	}
}

// 三块资源区块都在真实设置页里渲染，空列表时不崩。
func TestSettingsSectionsRender(t *testing.T) {
	a, _ := connectFake(t)
	s := NewSettings(a)
	s.tab = SettingsAdvanced
	// 资源已加载：否则页面只显示「加载中」，三块都不渲染。
	s.resourcesFor = a.Hello()
	a.SetMCPServersForTest([]protocol.MCPServerInfo{{ID: "one", Name: "example-server", State: protocol.MCPServerActive}})
	t.Cleanup(s.Close)

	tester := ui.NewTester(s.View, 600, 860)
	tester.SetLocale("en")
	tester.Frame()

	msg := locales.In("en")
	for _, want := range []string{msg.SettingsSkillSection(), msg.SettingsMCP(), msg.SettingsMemorySection()} {
		if !tester.HasText(want) {
			t.Fatalf("section %q missing: %q", want, tester.Texts())
		}
	}
}
