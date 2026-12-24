package ui

import (
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// appearanceOptions 是外观选择的顺序，与设置页展示一致。
var appearanceOptions = []mygo.ThemeSource{mygo.ThemeSystem, mygo.ThemeLight, mygo.ThemeDark}

func appearanceLabel(msg locales.Messages, source mygo.ThemeSource) string {
	switch source {
	case mygo.ThemeLight:
		return msg.SettingsAppearanceLight()
	case mygo.ThemeDark:
		return msg.SettingsAppearanceDark()
	}
	return msg.SettingsAppearanceSystem()
}

// 只调 MyGo 的后端外观覆盖，不写 Runtime 的 config.theme（那是 TUI 的主题名）。
// 不持久化：MyGo 的 SetSource 本身不保存，重启回到跟随系统。
func applyAppearance(source mygo.ThemeSource) {
	mygo.Theme.SetSource(source)
}

func currentAppearance() mygo.ThemeSource { return mygo.Theme.Source() }

func (s *Settings) appearanceField(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	current := currentAppearance()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg.SettingsAppearance()).FontSize(bodyFontSize).
			TextColor(nrgba(theme.Text)).Grow(1)
		inlineSegmented(c, theme, func() {
			for _, option := range appearanceOptions {
				source := option
				selected := current == source
				button := quietTextAction(c, theme, appearanceLabel(msg, source), !s.busy && !selected).
					Role(ui.RoleTab).AccessSelected(selected).Padding(3, 10).Radius(7)
				if selected {
					button.Background(nrgba(theme.SurfaceRaised)).DimDisabled(false).
						Shadow(0, 1, 4, 0, nrgba(theme.Shadow))
				}
				if button.Clicked() {
					applyAppearance(source)
					s.app.NotifyChange()
				}
			}
		})
	})
}
