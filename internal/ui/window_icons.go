package ui

import "github.com/egoist/mygo/ui"

var (
	windowSidebarIcon  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="4.5" width="18" height="15" rx="2.5"/><path d="M9 5v14M5.5 8h1M5.5 11h1"/></svg>`))
	windowSettingsIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"><path d="M4 6h9m4 0h3M4 12h3m4 0h9M4 18h11m4 0h1"/><circle cx="15" cy="6" r="2"/><circle cx="9" cy="12" r="2"/><circle cx="17" cy="18" r="2"/></svg>`))
	windowFolderIcon   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/></svg>`))
	// 展开/收起箭头：收起指右，展开指下。
	chevronRightIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M9 5l7 7-7 7"/></svg>`))
	chevronDownIcon  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 9l7 7 7-7"/></svg>`))
	// 更新横幅的图标：向上的箭头加托盘，对应更新语义。
	updateIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M12 4v11m0 0l-4-4m4 4l4-4M5 19h14"/></svg>`))
)

func windowIconAction(c *ui.Context, theme Theme, label string, icon *ui.SVG, active bool) ui.Element {
	button := quietAction(c, theme, label, true).Size(36, 36).Shrink(0).Tooltip(label)
	ink := theme.TextMuted
	if active {
		button.Background(nrgba(theme.AccentSoft))
		ink = theme.Accent
	}
	button.Children(func() { ui.Icon(c, icon).Role(ui.RoleNone).Size(23, 23).TextColor(nrgba(ink)) })
	return button
}
