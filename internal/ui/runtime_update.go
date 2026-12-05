package ui

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// SettingsVersions 复用主窗口的更新状态，不启动第二个检查器。
func (s *Screen) SettingsVersions() SettingsVersionsOptions {
	return SettingsVersionsOptions{
		Updater: s.updater, InstallAppUpdate: s.installUpdate,
		Runtime: func(hello *protocol.HelloResult, msg locales.Messages) SettingsRuntimeInfo {
			info := s.status.runtimeInfo(hello, msg)
			// 设置里只展示版本；只有无法开聊时才在主窗口提供组件恢复。
			info.Action, info.ActionLabel = nil, ""
			// 版本号可点开所在目录：托管在 ~/.suna，自装在它自己的位置。
			if binary := s.app.RuntimeBinary(); binary != "" {
				info.RevealDir = filepath.Dir(binary)
			}
			return info
		},
	}
}

func (s *StatusScreen) runtimeInfo(hello *protocol.HelloResult, msg locales.Messages) SettingsRuntimeInfo {
	info := SettingsRuntimeInfo{}
	if s.app.RuntimeManagedDaemonVerified() {
		info.Ownership = SettingsRuntimeManaged
		if s.app.Status() == app.StatusIncompatible {
			switch {
			case s.app.CanUpdateRuntime():
				info.Hint = msg.RuntimePairedVersion(s.app.PairedRuntimeTag())
				info.ActionLabel, info.Action = msg.ActionUpdateRuntime(), s.updateRuntime
			case s.app.RuntimeUpgradeAvailable():
				info.Hint = msg.RuntimeUpdateCloseClients()
			default:
				info.Hint = msg.RuntimeUpdateUnavailable()
			}
		}
	} else if !s.app.RuntimeManaged() && (hello != nil || s.app.Status() == app.StatusIncompatible) {
		info.Ownership = SettingsRuntimeExternal
		if s.app.Status() == app.StatusIncompatible {
			info.Hint = msg.RuntimeUpdateExternal()
		}
	} else if s.app.Status() == app.StatusIncompatible {
		info.Hint = msg.RuntimeUpdateUnavailable()
	}
	info.ActionDisabled = s.app.Starting()
	if label, _ := s.runtimeUpdateFeedback(msg); label != "" && s.app.Status() != app.StatusIncompatible {
		info.Hint = label
		info.ActionDisabled = info.ActionDisabled || s.runtimeUpdateInProgress()
	}
	return info
}

func (s *StatusScreen) runtimeUpdateInProgress() bool {
	s.mu.Lock()
	busy := s.runtimeUpdating
	s.mu.Unlock()
	return busy || s.app.RuntimeUpdate().Phase != ""
}

func (s *StatusScreen) updateRuntime() {
	if s.app.Starting() || !s.app.CanUpdateRuntime() {
		return
	}
	s.mu.Lock()
	if s.runtimeUpdating {
		s.mu.Unlock()
		return
	}
	s.runtimeUpdating, s.runtimeUpdateError = true, nil
	s.mu.Unlock()
	s.app.NotifyChange()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		err := s.app.UpdateRuntime(ctx)
		s.mu.Lock()
		s.runtimeUpdating, s.runtimeUpdateError = false, err
		s.mu.Unlock()
		s.app.NotifyChange()
	}()
}

func (s *StatusScreen) runtimeUpdateFeedback(msg locales.Messages) (label string, failed bool) {
	switch update := s.app.RuntimeUpdate(); update.Phase {
	case app.RuntimeUpdateChecking:
		return msg.RuntimeUpdateChecking(), false
	case app.RuntimeUpdateWaiting:
		return msg.RuntimeUpdateWaiting(), false
	case app.RuntimeUpdateInstalling:
		return installPhaseLabel(update.Install), false
	case app.RuntimeUpdateReconnecting:
		return msg.RuntimeUpdateReconnecting(), false
	}
	s.mu.Lock()
	busy, err := s.runtimeUpdating, s.runtimeUpdateError
	s.mu.Unlock()
	switch {
	case busy:
		return msg.RuntimeUpdateChecking(), false
	case err == nil:
		return "", false
	case errors.Is(err, app.ErrRuntimeUpdateBusy), errors.Is(err, app.ErrRuntimeUpdateDeferred):
		return msg.RuntimeUpdateBusy(), true
	case errors.Is(err, app.ErrRuntimeUpdateUnavailable):
		return msg.RuntimeUpdateUnavailable(), true
	default:
		return msg.RuntimeUpdateFailed() + " " + err.Error(), true
	}
}

func (s *StatusScreen) runtimeUpdateNotice(c *ui.Context, theme Theme) {
	state := s.app.RuntimeUpdate()
	if state.Phase == app.RuntimeUpdateInstalling {
		s.installProgress(c, theme, state.Install)
		return
	}
	msg := locales.In(c.Locale())
	label, failed := s.runtimeUpdateFeedback(msg)
	if label == "" {
		return
	}
	color := theme.TextMuted
	if failed {
		color = theme.Danger
	}
	ui.Text(c, label).Role(ui.RoleStatus).FontSize(metaFontSize).TextColor(nrgba(color)).TextAlign(ui.Center)
}
