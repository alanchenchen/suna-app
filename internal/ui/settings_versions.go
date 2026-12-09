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

// 关于页。
//
// 设计取向：版本是"查得到"的信息。两块分组各有自己的标题，组内只有
// 标签与值，不再重复一遍组名；更新记录是 App 的一部分，放在 App 组内，
// 而不是夹在两块之间当第三块。

// versionGroup 是一块带标题的分组。
//
// 分组只做视觉边界，不带交互：点分组本身不该触发任何事。
func versionGroup(c *ui.Context, theme Theme, title string, rows func()) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, title).FontSize(hintFontSize).Bold().
			TextColor(nrgba(theme.TextMuted)).Padding(0, 2)
		ui.Column(c).FillWidth().Padding(12).Gap(4).Radius(10).
			Background(nrgba(theme.Surface)).Children(rows)
	})
}

// versionLine 绘制「标签 —— 值 —— 操作」一行。
//
// 标签定宽、值紧跟其后：短标签配长值时不把值推到行尾，
// 读起来是「版本 0.3.3」而不是两列。操作仍在行尾。
func versionLine(c *ui.Context, theme Theme, label, value string, trailing func()) {
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).Shrink(0)
		ui.Text(c, value).FontSize(metaFontSize).Font("monospace").
			TextColor(nrgba(theme.Text)).Selectable().Grow(1).MinWidth(0)
		if trailing != nil {
			trailing()
		}
	})
}

// statusDot 是一个状态指示点：成功实心、失败描边、进行中半透明。
func statusDot(c *ui.Context, theme Theme, kind string) {
	ink := theme.TextMuted
	switch kind {
	case "success":
		ink = theme.Success
	case "error":
		ink = theme.Danger
	case "busy":
		ink = theme.Accent
	}
	ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(nrgba(ink))
}

// appVersionGroup 绘制 App 版本、更新状态与更新记录。
func (s *Settings) appVersionGroup(c *ui.Context, theme Theme, msg locales.Messages) {
	v := &s.versions
	u := v.opts.Updater
	versionGroup(c, theme, msg.SettingsAboutApp(), func() {
		var trailing func()
		if u != nil {
			state := u.snapshot()
			if u.Enabled() && (state.state == UpdateIdle || state.state == UpdateChecking) {
				trailing = func() {
					if quietTextAction(c, theme, msg.ActionCheckAppUpdate(), v.cancel == nil && s.update != nil && !s.closed).Clicked() {
						c.CloseToast(appUpdateToastID)
						s.checkAppUpdate(u)
					}
				}
			}
		}
		versionLine(c, theme, msg.SettingsVersionLabel(), CurrentVersion(), trailing)
		if u == nil {
			s.releaseNotesRow(c, theme, msg)
			return
		}
		state := u.snapshot()
		if !u.Enabled() {
			ui.Text(c, msg.UpdateDisabled()).FillWidth().
				FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			s.releaseNotesRow(c, theme, msg)
			return
		}
		if state.state == UpdateChecking || (state.state == UpdateIdle && v.cancel != nil) {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				statusDot(c, theme, "busy")
				ui.Text(c, msg.UpdateChecking()).Role(ui.RoleStatus).
					FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			})
			s.releaseNotesRow(c, theme, msg)
			return
		}
		install := v.opts.InstallAppUpdate
		if s.app.Starting() || s.app.RuntimeUpdate().Phase != "" {
			install = nil
		}
		// 可用更新是这个页面上唯一需要用户动手的事，给一行独立强调。
		if state.state == UpdateAvailable || state.state == UpdateFailed {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Padding(2, 0).Children(func() {
				ui.Text(c, msg.UpdateAvailable(state.version)).FontSize(metaFontSize).
					TextColor(nrgba(theme.Text)).Grow(1).MinWidth(0)
				if actionCursor(ui.Button(c, msg.ActionInstallRestart()).Disabled(install == nil), install != nil).Clicked() {
					install()
				}
			})
			s.releaseNotesRow(c, theme, msg)
			return
		}
		u.updateBanner(c, theme, state, install)
		s.releaseNotesRow(c, theme, msg)
	})
}

// releaseNotesRow 是分组内的一行：展开箭头 + 更新记录。
//
// 默认收起：关于页是查版本的地方，展开长 Markdown 会把下面内容推远。
func (s *Settings) releaseNotesRow(c *ui.Context, theme Theme, msg locales.Messages) {
	notes := s.versions.notes()
	if notes == "" {
		return
	}
	expanded := s.versions.notesOpen
	trigger := ui.ButtonBase(c).Role(ui.RoleDisclosure).Label(msg.ReleaseNotes()).Expanded(expanded).
		FillWidth().Radius(6).Padding(2, 0).Cursor(ui.CursorPointer).
		OnClick(func() { s.versions.notesOpen = !s.versions.notesOpen })
	trigger.Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			// 箭头占位与标签同宽，让「更新记录」和上面的「版本」左对齐。
			ui.Box(c).Size(12, 12).Shrink(0).Children(func() {
				disclosureChevron(c, theme, expanded)
			})
			ui.Text(c, msg.ReleaseNotes()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		})
	})
	if !expanded {
		return
	}
	ui.Scroll(c).FillWidth().MaxHeight(updateNotesMaxHeight).Scrollbars(true).Focusable().
		Label(msg.ReleaseNotes()).Children(func() {
		markdown.View(c, notes, &markdown.Options{
			Theme: &markdown.Theme{
				FontSize: hintFontSize, Text: nrgba(theme.TextMuted),
				Strong: nrgba(theme.Text), BlockSpacing: 0.4,
			},
			Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1},
		})
	})
}

// runtimeVersionGroup 绘制 Runtime 版本与归属。
func (s *Settings) runtimeVersionGroup(c *ui.Context, theme Theme, msg locales.Messages) {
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
	versionGroup(c, theme, msg.SettingsAboutRuntime(), func() {
		var trailing func()
		if info.Action != nil && info.ActionLabel != "" {
			trailing = func() {
				if quietTextAction(c, theme, info.ActionLabel, !info.ActionDisabled && !s.closed).Clicked() && s.app.Hello() == hello {
					info.Action()
				}
			}
		}
		if info.RevealDir == "" {
			versionLine(c, theme, msg.SettingsVersionLabel(), version, trailing)
		} else {
			versionLine(c, theme, msg.SettingsVersionLabel(), version, func() {
				if trailing != nil {
					trailing()
				}
				// 版本可点时才给手型与悬停反馈。
				reveal := ui.ButtonBase(c).Gap(2).Radius(6).Padding(2, 6).Shrink(0).
					Role(ui.RoleButton).Label(msg.SettingsRuntimeReveal(version)).Cursor(ui.CursorPointer)
				if reveal.Hovered() || reveal.Focused() {
					reveal.Background(nrgba(theme.SurfaceRaised))
				}
				if reveal.Clicked() {
					if err := openPath(info.RevealDir); err != nil {
						s.err = err.Error()
					}
				}
				reveal.Children(func() {
					ui.Icon(c, windowFolderIcon).Role(ui.RoleNone).Size(12, 12).
						TextColor(nrgba(theme.TextMuted))
				})
			})
		}
		// 托管安装不解释归属：用户不需要知道是谁装的，只需要知道能用。
		if info.Ownership == SettingsRuntimeExternal {
			ui.Text(c, msg.SettingsRuntimeExternal()).FillWidth().
				FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		}
		if info.Hint != "" {
			ui.Text(c, info.Hint).FillWidth().
				FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		}
	})
}

// versionsSection 绘制关于页的版本区。
func (s *Settings) versionsSection(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(18).Children(func() {
		s.appVersionGroup(c, theme, msg)
		s.runtimeVersionGroup(c, theme, msg)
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
