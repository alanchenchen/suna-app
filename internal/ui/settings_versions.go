package ui

import (
	"context"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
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
}

const appUpdateToastID = "settings-app-update"

func (s *Settings) versionsSection(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Text(c, msg.SettingsAbout()).Role(ui.RoleHeading).FontSize(metaFontSize).Bold().TextColor(nrgba(theme.Text))
		s.appVersionRow(c, theme, msg)
		s.runtimeVersionRow(c, theme, msg)
	})
}

func (s *Settings) appVersionRow(c *ui.Context, theme Theme, msg locales.Messages) {
	v := &s.versions
	u := v.opts.Updater
	if u == nil {
		s.field(c, theme, msg.SettingsAppVersion(), CurrentVersion())
		return
	}
	state := u.snapshot()
	enabled := u.Enabled()
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		versionLabel(c, theme, msg.SettingsAppVersion(), CurrentVersion(), "")
		if enabled && (state.state == UpdateIdle || state.state == UpdateChecking) {
			if quietTextAction(c, theme, msg.ActionCheckAppUpdate(), v.cancel == nil && s.update != nil && !s.closed).Clicked() {
				c.CloseToast(appUpdateToastID)
				s.checkAppUpdate(u)
			}
		}
	})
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
	// 托管安装不解释归属：用户不需要知道是谁装的，只需要知道能用。
	// 只有单独安装时才需要说明，因为更新方式不同。
	var ownership string
	if info.Ownership == SettingsRuntimeExternal {
		ownership = msg.SettingsRuntimeExternal()
	}
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		s.runtimeVersionLabel(c, theme, msg, version, ownership, info.RevealDir)
		if info.Action != nil && info.ActionLabel != "" {
			if quietTextAction(c, theme, info.ActionLabel, !info.ActionDisabled && !s.closed).Clicked() && s.app.Hello() == hello {
				info.Action()
			}
		}
	})
	if info.Hint != "" {
		ui.Text(c, info.Hint).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
	}
}

// runtimeVersionLabel 绘制 Runtime 版本；有位置时整行可点击打开目录。
func (s *Settings) runtimeVersionLabel(c *ui.Context, theme Theme, msg locales.Messages, version, ownership, dir string) {
	content := func() {
		ui.Text(c, msg.SettingsRuntimeVersion()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, version).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		if ownership != "" {
			ui.Text(c, ownership).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
	}
	if dir == "" {
		ui.Column(c).Grow(1).Gap(2).Children(content)
		return
	}
	// 可点时才给悬停反馈与手型光标，否则看起来像能点却没反应。
	row := ui.ButtonBase(c).Grow(1).MinWidth(0).Gap(2).Radius(6).Padding(2, 4).
		Role(ui.RoleButton).Label(msg.SettingsRuntimeReveal(version)).Cursor(ui.CursorPointer)
	if row.Hovered() || row.Focused() {
		row.Background(nrgba(theme.Surface))
	}
	if row.Clicked() {
		if err := openPath(dir); err != nil {
			s.err = err.Error()
		}
	}
	row.Children(content)
}

func versionLabel(c *ui.Context, theme Theme, label, version, ownership string) {
	ui.Column(c).Grow(1).Gap(2).Children(func() {
		ui.Text(c, label).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, version).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		if ownership != "" {
			ui.Text(c, ownership).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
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
