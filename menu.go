package main

import (
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
)

// appMenu 构建应用菜单。
//
// macOS 上必须有 App 菜单才有 Cmd+Q、Cmd+,、Cmd+H 等标准快捷键；
// Windows 上同一份模板会渲染成窗口菜单栏，角色项自动省略。
//
// 菜单标签在语言切换后需要重建：mygo.App.OnLocaleChanged 里重新 SetMenu。
func appMenu(application *appRef) *mygo.Menu {
	app := &mygo.MenuItem{Role: mygo.RoleAppMenu}
	if application.uninstall != nil {
		app.Submenu = []*mygo.MenuItem{
			{Role: mygo.RoleAbout},
			mygo.Separator(),
			{Label: locales.UninstallMenu(), Click: func(*mygo.MenuItem, *mygo.Window) { application.uninstall() }},
			mygo.Separator(),
			{Role: mygo.RoleServices},
			mygo.Separator(),
			{Role: mygo.RoleHide}, {Role: mygo.RoleHideOthers}, {Role: mygo.RoleUnhide},
			mygo.Separator(),
			{Role: mygo.RoleQuit},
		}
	}
	return mygo.NewMenu([]*mygo.MenuItem{
		app,
		{Label: locales.ActionSessions(), Submenu: []*mygo.MenuItem{
			{
				Label:       locales.MenuNewChat(),
				Accelerator: "CmdOrCtrl+N",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					application.newChat()
				},
			},
			{
				Label:       locales.MenuClearChat(),
				Accelerator: "CmdOrCtrl+Shift+N",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					application.clearChat()
				},
			},
			mygo.Separator(),
			{Role: mygo.RoleClose},
		}},
		{Role: mygo.RoleEditMenu},
		{Label: locales.MenuView(), Submenu: []*mygo.MenuItem{
			{
				Label:       locales.MenuSettings(),
				Accelerator: "CmdOrCtrl+,",
				Click: func(*mygo.MenuItem, *mygo.Window) {
					application.openSettings()
				},
			},
			mygo.Separator(),
			{Role: mygo.RoleMinimize},
			{Role: mygo.RoleZoom},
		}},
		{Role: mygo.RoleWindowMenu},
		{Role: mygo.RoleHelp},
	})
}
