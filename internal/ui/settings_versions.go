package ui

import (
	"context"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// SettingsVersionsOptions 连接现有的更新入口，不在设置窗口建立第二个 Updater。
type SettingsVersionsOptions struct {
	Updater          *Updater
	InstallAppUpdate func()
	// Runtime 返回当前握手对应的可选说明与操作，只在 UI 线程调用。
	Runtime func(*protocol.HelloResult, locales.Messages) SettingsRuntimeInfo
}

// SettingsRuntimeOwnership 描述当前连接的 Runtime 归属，未知时不显示。
type SettingsRuntimeOwnership uint8

const (
	SettingsRuntimeUnknown SettingsRuntimeOwnership = iota
	SettingsRuntimeManaged
	SettingsRuntimeExternal
)

// SettingsRuntimeInfo 是 Runtime 行的展示信息；Runtime 版本始终直接取自握手。
// Action 在 UI 线程调用，不应阻塞；更新与归属校验由调用方负责。
type SettingsRuntimeInfo struct {
	Ownership      SettingsRuntimeOwnership
	Hint           string
	ActionLabel    string
	ActionDisabled bool
	Action         func()
	// RevealDir 是版本号可点击打开的位置；空表示不可点。
	RevealDir string
}

// SetVersionsOptions 在首次绘制设置窗口之前注入版本与更新入口。
func (s *Settings) SetVersionsOptions(opts SettingsVersionsOptions) { s.versions.opts = opts }

type settingsVersions struct {
	opts     SettingsVersionsOptions
	cancel   context.CancelFunc
	feedback updateCheckResult
	// releaseNotes 是当前版本的更新记录，首次绘制时读一次；文件不变，不重复读。
	releaseNotes     string
	releaseNotesRead bool
	// notesOpen 记录更新记录是否展开；只在 UI 线程读写。
	notesOpen bool
}

// notes 返回当前版本的更新记录，只读一次。
func (v *settingsVersions) notes() string {
	if !v.releaseNotesRead {
		v.releaseNotes, v.releaseNotesRead = currentReleaseNotes(), true
	}
	return v.releaseNotes
}

const appUpdateToastID = "settings-app-update"

func (s *Settings) versionsSection(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, msg.SettingsAbout()).Role(ui.RoleHeading).FontSize(metaFontSize).Bold().TextColor(nrgba(theme.Text))
		s.appVersionRow(c, theme, msg)
		s.releaseNotesRow(c, theme, msg)
		s.runtimeVersionRow(c, theme, msg)
	})
}

// releaseNotesRow 展示当前版本的更新记录。
//
// 紧跟在 App 版本下面：它记录的是 App 自己的版本，不是 Runtime 的。
// 默认收起：关于页是查版本的地方，展开长 Markdown 会把下面内容推远。
// 内容来自随包发布的 CHANGELOG.md，与 Release 正文同源，不请求网络。
func (s *Settings) releaseNotesRow(c *ui.Context, theme Theme, msg locales.Messages) {
	notes := s.versions.notes()
	if notes == "" {
		return
	}
	expanded := s.versions.notesOpen
	ui.ButtonBase(c).Role(ui.RoleDisclosure).Label(msg.ReleaseNotes()).Expanded(expanded).
		AlignSelf(ui.Start).Radius(5).Cursor(ui.CursorPointer).
		OnClick(func() { s.versions.notesOpen = !s.versions.notesOpen }).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			disclosureChevron(c, theme, expanded)
			ui.Text(c, msg.ReleaseNotes()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		})
	})
	if expanded {
		ui.Scroll(c).FillWidth().MaxHeight(updateNotesMaxHeight).Scrollbars(true).Focusable().
			Label(msg.ReleaseNotes()).Children(func() {
			markdown.View(c, notes, &markdown.Options{
				Theme:  &markdown.Theme{FontSize: hintFontSize, Text: nrgba(theme.TextMuted), Strong: nrgba(theme.Text), BlockSpacing: 0.4},
				Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1},
			})
		})
	}
}

// disclosureChevron 绘制展开/收起箭头：收起指向右，展开指向下。
//
// 用 SVG 而不是 Painter.Line：Draw 回调里拿到的矩形在紧凑行内可能不足
// 一个像素，手画线会整条消失。
func disclosureChevron(c *ui.Context, theme Theme, expanded bool) {
	icon := chevronRightIcon
	if expanded {
		icon = chevronDownIcon
	}
	ui.Icon(c, icon).Role(ui.RoleNone).Size(12, 12).Shrink(0).TextColor(nrgba(theme.TextMuted))
}

func (s *Settings) appVersionRow(c *ui.Context, theme Theme, msg locales.Messages) {
	v := &s.versions
	u := v.opts.Updater
	if u == nil {
		versionRow(c, theme, msg.SettingsAppVersion(), CurrentVersion(), nil)
		return
	}
	state := u.snapshot()
	enabled := u.Enabled()
	var trailing func()
	if enabled && (state.state == UpdateIdle || state.state == UpdateChecking) {
		trailing = func() {
			if quietTextAction(c, theme, msg.ActionCheckAppUpdate(), v.cancel == nil && s.update != nil && !s.closed).Clicked() {
				c.CloseToast(appUpdateToastID)
				s.checkAppUpdate(u)
			}
		}
	}
	versionRow(c, theme, msg.SettingsAppVersion(), CurrentVersion(), trailing)
	if !enabled {
		ui.Text(c, msg.UpdateDisabled()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		return
	}
	if state.state == UpdateChecking || (state.state == UpdateIdle && v.cancel != nil) {
		ui.Text(c, msg.UpdateChecking()).Role(ui.RoleStatus).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	}
	install := v.opts.InstallAppUpdate
	if s.app.Starting() || s.app.RuntimeUpdate().Phase != "" {
		install = nil
	}
	// 设置页已经列出了版本与检查按钮，再画一份完整横幅就是重复。
	// 可用更新只给一行紧凑提示 + 安装按钮；下载/重启这类进行中的状态
	// 必须完整可见，继续用共享横幅。
	if state.state == UpdateAvailable || state.state == UpdateFailed {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, msg.UpdateAvailable(state.version)).FontSize(metaFontSize).
				TextColor(nrgba(theme.TextMuted)).Grow(1)
			if actionCursor(ui.Button(c, msg.ActionInstallRestart()).Disabled(install == nil), install != nil).Clicked() {
				install()
			}
		})
		return
	}
	u.updateBanner(c, theme, state, install)
}

// runtimeVersionRow 绘制 Runtime 版本。
//
// 布局与 App 版本一致：标签在左、值在右的单行；归属与更新说明另起一行。
// 三行堆叠（标签/版本/归属）会把一行信息拆成三行，读起来很散。
func (s *Settings) runtimeVersionRow(c *ui.Context, theme Theme, msg locales.Messages) {
	hello := s.app.Hello()
	version := msg.SettingsRuntimeNotConnected()
	if hello != nil {
		version = hello.RuntimeVersion
		if strings.TrimSpace(version) == "" {
			version = msg.SettingsVersionUnavailable()
		}
	}
	var info SettingsRuntimeInfo
	if get := s.versions.opts.Runtime; get != nil && (hello != nil || s.app.Status() == app.StatusIncompatible || s.app.RuntimeUpdate().Phase != "") {
		info = get(hello, msg)
	}
	var trailing func()
	if info.Action != nil && info.ActionLabel != "" {
		trailing = func() {
			if quietTextAction(c, theme, info.ActionLabel, !info.ActionDisabled && !s.closed).Clicked() && s.app.Hello() == hello {
				info.Action()
			}
		}
	}
	s.runtimeVersionValue(c, theme, msg, version, info.RevealDir, trailing)

	// 托管安装不解释归属：用户不需要知道是谁装的，只需要知道能用。
	// 只有单独安装时才需要说明，因为更新方式不同。
	if info.Ownership == SettingsRuntimeExternal {
		ui.Text(c, msg.SettingsRuntimeExternal()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
	}
	if info.Hint != "" {
		ui.Text(c, info.Hint).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
	}
}

// runtimeVersionValue 绘制「标签 —— 版本 —— 可选操作」一行；有位置时版本可点击。
func (s *Settings) runtimeVersionValue(c *ui.Context, theme Theme, msg locales.Messages, version, dir string, trailing func()) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg.SettingsRuntimeVersion()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text)).Grow(1).MinWidth(0)
		if dir == "" {
			ui.Text(c, version).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		} else {
			// 可点时才给悬停反馈与手型光标，否则看起来像能点却没反应。
			label := ui.ButtonBase(c).Gap(2).Radius(6).Padding(2, 6).Shrink(0).
				Role(ui.RoleButton).Label(msg.SettingsRuntimeReveal(version)).Cursor(ui.CursorPointer)
			if label.Hovered() || label.Focused() {
				label.Background(nrgba(theme.Surface))
			}
			if label.Clicked() {
				if err := openPath(dir); err != nil {
					s.err = err.Error()
				}
			}
			label.Children(func() {
				ui.Text(c, version).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
			})
		}
		if trailing != nil {
			trailing()
		}
	})
}

// versionRow 是「标签 —— 值 —— 可选操作」的单行布局。
func versionRow(c *ui.Context, theme Theme, label, value string, trailing func()) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(bodyFontSize).TextColor(nrgba(theme.Text)).Grow(1).MinWidth(0)
		ui.Text(c, value).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		if trailing != nil {
			trailing()
		}
	})
}

// checkAppUpdate 由当前窗口管理手动检查的 context；若加入启动检查，关闭窗口只取消等待。
func (s *Settings) checkAppUpdate(u *Updater) {
	check, started := u.beginCheck()
	if check == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	s.versions.cancel = cancel
	s.versions.feedback = updateCheckNone
	update, notify := s.update, s.app.NotifyChange
	go func() {
		defer cancel()
		if started {
			u.runCheck(ctx, check, notify)
		}
		result := check.wait(ctx)
		update(func() {
			if !s.closed {
				s.versions.cancel = nil
				s.versions.feedback = result
			}
		})
	}()
}

func (v *settingsVersions) cancelCheck() {
	if v.cancel != nil {
		v.cancel()
		v.cancel = nil
	}
}

// showFeedback 在设置窗口下一帧按当前语言生成一次 toast；有更新时使用共享横幅。
func (v *settingsVersions) showFeedback(c *ui.Context) {
	msg := locales.In(c.Locale())
	toast := settingsToast(appUpdateToastID, "", "")
	switch v.feedback {
	case updateCheckUpToDate:
		toast.Title, toast.Type = msg.UpdateUpToDate(), "success"
	case updateCheckDisabled:
		toast.Title = msg.UpdateDisabled()
	case updateCheckFailed:
		toast = settingsToast(appUpdateToastID, msg.UpdateCheckFailed(), "error")
	default:
		return
	}
	v.feedback = updateCheckNone
	c.AddToast(toast)
}
