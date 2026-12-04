// Suna 是 Suna Runtime 的官方桌面客户端。
//
// 它直接连接本机已安装的 Runtime daemon，不启动第二个 Agent runtime，
// 也不经过 HTTP/WebView 转发层：所有业务语义都来自公开 TCP NDJSON protocol。
package main

import (
	"context"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	appui "github.com/alanchenchen/suna-app/internal/ui"
	"github.com/alanchenchen/suna-app/internal/version"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// defaultHeight 按屏幕工作区决定初始高度。
//
// 写死 860 在 900 高的笔记本屏幕上几乎占满，看起来像最大化。
// 大屏仍用设计值，小屏按比例收缩，并留出四周呼吸空间。
// 用户仍可自由拖拽，MyGo 会记住尺寸。
func defaultHeight() int {
	const designHeight = 860
	display := mygo.Screen.PrimaryDisplay()
	if display.WorkArea.Height <= 0 {
		return designHeight
	}
	limit := int(float64(display.WorkArea.Height) * 0.72)
	return max(minHeight, min(designHeight, limit))
}

// minHeight 与窗口选项里的 MinHeight 一致。
const minHeight = 620

func main() {
	if code, handled := runInstallerCommand(os.Args[1:]); handled {
		os.Exit(code)
	}
	application := app.New()
	screen := appui.NewScreen(application, appui.LightTheme())

	// 单实例：第二次启动聚焦已有窗口，不建立第二条 Runtime 连接。
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	mygo.App.WhenReady(func() {
		// 首次启动按系统偏好选语言；之后跟随用户在设置里的选择。
		appui.InitLanguage()

		opts := mygo.WindowOptions{
			Title:     "Suna",
			Width:     720,
			Height:    defaultHeight(),
			MinWidth:  520,
			MinHeight: 620,
			// MyGo 保存窗口位置与尺寸。
			StateKey: "main",
			Content:  ui.View(screen.View),
		}
		if runtime.GOOS == "darwin" {
			// 内容延伸到原生红绿灯下，MyGo 报告实际避让范围。
			// 23pt 顶边距使标准红绿灯与 60pt 内容工具栏大致居中。
			opts.TitleBarStyle = mygo.TitleBarHidden
			opts.TrafficLightPosition = &mygo.Point{X: 16, Y: 23}
		}
		window := mygo.NewWindow(opts)

		screen.SetTheme(currentTheme())
		// 退出流程中不再拦截窗口关闭：prepareQuit 会关闭所有窗口，
		// 若 OnClose 仍 PreventDefault，Cmd+Q 和菜单退出就永远退不出去。
		// MyGo 没有公开 Quitting()，用自己维护的标志位区分两种关闭。
		var quitting bool
		mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
			if !e.SessionEnding && !screen.AllowUpdateQuit() {
				e.PreventDefault()
				return
			}
			quitting = true
		})
		mygo.App.OnQuitCanceled(func() {
			quitting = false
			screen.UpdateQuitCanceled()
		})

		// 关闭窗口：macOS 只隐藏，App 留在 Dock；Windows 关闭最后一个窗口就退出。
		// 两种情况都不主动取消 Runtime 任务。
		window.OnClose(func(e *mygo.CloseEvent) {
			if runtime.GOOS != "darwin" || quitting {
				return // 让窗口关闭，OnWillQuit 统一断开连接。
			}
			// 隐藏而不是关闭：连接保持，推送不断，点 Dock 图标可立即恢复。
			e.PreventDefault()
			window.Hide()
		})

		// macOS 的最后一个窗口隐藏后 App 不退出；点 Dock 图标重新显示。
		mygo.App.OnWindowAllClosed(func() {
			if runtime.GOOS != "darwin" {
				mygo.App.Quit()
			}
		})
		mygo.App.OnActivate(func(hasVisibleWindows bool) {
			if !hasVisibleWindows {
				window.Show()
				window.Focus()
			}
		})

		// 真正退出时才 detach 当前会话并断开连接。
		// OS 结束会话时不阻塞：进程可能随时被结束，只尽力断开。
		mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
			if e.SessionEnding {
				_ = application.Close()
				return
			}
			shutdownApp(application)
		})

		// 子窗口引用只在 UI 线程读取和变更。
		var settingsWindow *mygo.Window
		redraw := func() {
			screen.SetTheme(currentTheme())
			window.Invalidate()
			if settingsWindow != nil {
				settingsWindow.Invalidate()
			}
		}
		stopTheme := mygo.Theme.OnUpdated(redraw)
		window.OnClosed(stopTheme)
		// 外观只跟随系统：Runtime 的 config.theme 是 TUI 的主题名，App 不读也不写，
		// 避免把用户的自定义主题覆盖成 light/dark。
		application.SetOnChange(func() {
			window.Update(redraw)
		})

		ref := &appRef{
			app: application,
			openSettings: func() {
				if settingsWindow != nil {
					settingsWindow.Focus()
					return
				}
				settingsWindow = openSettings(application, screen, window)
				settingsWindow.OnClosed(func() { settingsWindow = nil })
			},
			newChat:   screen.NewChat,
			clearChat: screen.ClearChat,
			uninstall: macUninstall(window, screen.CanUninstall),
		}
		mygo.App.SetMenu(appMenu(ref))
		window.OnClosed(mygo.App.OnLocaleChanged(func(string) { mygo.App.SetMenu(appMenu(ref)) }))

		appui.SetOpenSettings(ref.openSettings)
		appui.SetOpenModelWizardWithIntent(openModelWizard)

		// 启动后静默检查 App 自身更新；与 Runtime 更新是两条独立路径。
		screen.CheckUpdate()

		go application.Start(context.Background(), version.IsUpdateRelaunch(os.Args[1:], version.Current()))
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
	_ = application.Close()
}

// shutdownApp 在退出前 detach 当前会话并断开连接。
//
// 有期限：Runtime 无响应时不能拦住用户退出。
func shutdownApp(application *app.App) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	application.Shutdown(ctx)
}

// appRef 把菜单动作转发到 UI 层。
type appRef struct {
	app          *app.App
	openSettings func()
	newChat      func()
	clearChat    func()
	uninstall    func()
}

// currentTheme 读取应用的生效外观（始终跟随系统）。
func currentTheme() appui.Theme {
	if mygo.Theme.IsDark() {
		return appui.DarkTheme()
	}
	return appui.LightTheme()
}

// openSettings 打开设置窗口。
func openSettings(application *app.App, screen *appui.Screen, parent *mygo.Window) *mygo.Window {
	settings := appui.NewSettings(application)
	settings.SetTheme(currentTheme())
	settings.SetVersionsOptions(screen.SettingsVersions())
	window := mygo.NewWindow(mygo.WindowOptions{
		Title:     locales.ActionSettings(),
		Width:     520,
		Height:    640,
		MinWidth:  420,
		MinHeight: 480,
		StateKey:  "settings",
		Hidden:    true,
		Content: ui.View(func(c *ui.Context) {
			settings.SetTheme(currentTheme())
			settings.View(c)
		}),
	})
	settings.BindWindow(window.Update)
	window.OnClosed(settings.Close)
	// 读取 MyGo 恢复后的尺寸，覆盖旧位置，避免先在旧屏幕闪现。
	anchor := parent.Bounds()
	workArea := mygo.Screen.DisplayMatching(anchor).WorkArea
	window.SetBounds(centerSettingsBounds(anchor, window.Bounds(), workArea))
	window.OnReadyToShow(window.Show)
	window.Invalidate()
	return window
}

// centerSettingsBounds 保留已恢复的窗口尺寸，只把位置对齐到主窗口。
// 靠近屏幕边缘时让标题栏留在可用区，避免上次的位置覆盖本次定位。
func centerSettingsBounds(parent, settings, workArea mygo.Rectangle) mygo.Rectangle {
	if parent.Width <= 0 || parent.Height <= 0 {
		return settings
	}
	settings.X = parent.X + (parent.Width-settings.Width)/2
	settings.Y = parent.Y + (parent.Height-settings.Height)/2
	if workArea.Width > 0 && workArea.Height > 0 {
		settings.X = min(max(settings.X, workArea.X), workArea.X+max(0, workArea.Width-settings.Width))
		settings.Y = min(max(settings.Y, workArea.Y), workArea.Y+max(0, workArea.Height-settings.Height))
	}
	return settings
}

// openModelWizard 打开模型添加向导。
func openModelWizard(application *app.App, intent appui.ModelWizardIntent) {
	wizard := appui.NewModelWizardWithIntent(application, intent)
	window := mygo.NewWindow(mygo.WindowOptions{
		Title:     wizard.Title(),
		Width:     480,
		Height:    600,
		MinWidth:  400,
		MinHeight: 460,
		StateKey:  "model-wizard",
		Content: ui.View(func(c *ui.Context) {
			wizard.SetTheme(currentTheme())
			wizard.View(c)
		}),
	})
	// 等当前视图构建结束再关闭，避免在按钮回调中销毁正在绘制的窗口。
	wizard.BindWindow(currentTheme(), window.Update, func() { window.Update(window.Close) })
	window.OnClosed(wizard.Close)
	window.Invalidate()
}
