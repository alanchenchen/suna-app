package ui

import (
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// appearanceOptions 是外观选择的顺序，与设置页展示一致。
var appearanceOptions = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

// appearanceLabel 返回外观选项的展示名。
func appearanceLabel(msg locales.Messages, source mygo.ThemeSource) string {
	switch source {
	case mygo.ThemeLight:
		return msg.SettingsAppearanceLight()
	case mygo.ThemeDark:
		return msg.SettingsAppearanceDark()
	}
	return msg.SettingsAppearanceSystem()
}

// applyAppearance 切换外观。
//
// 只调 MyGo 的后端外观覆盖，不写 Runtime 的 config.theme（那是 TUI 的主题名）。
// 不持久化：MyGo 的 SetSource 本身不保存，重启回到跟随系统。
func applyAppearance(source mygo.ThemeSource) {
	mygo.Theme.SetSource(source)
}

// currentAppearance 返回当前外观覆盖。
func currentAppearance() mygo.ThemeSource { return mygo.Theme.Source() }

// appearanceField 绘制外观选择：每个选项一个按钮。
func (s *Settings) appearanceField(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	current := currentAppearance()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg.SettingsAppearance()).FontSize(bodyFontSize).
			TextColor(nrgba(theme.Text)).Grow(1)
		for _, option := range appearanceOptions {
			source := option
			selected := current == source
			button := quietTextAction(c, theme, appearanceLabel(msg, source), !s.busy && !selected).
				Role(ui.RoleTab).AccessSelected(selected)
			if selected {
				button.Background(nrgba(theme.AccentSoft)).DimDisabled(false)
			}
			if button.Clicked() {
				applyAppearance(source)
				s.app.NotifyChange()
			}
		}
	})
}
