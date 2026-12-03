package ui

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// StatusScreen 绘制非就绪状态：连接中、未安装、不兼容、失败。
//
// 这一层是必需的：Runtime 未安装或 protocol 不兼容时，用户必须看到明确
// 原因与下一步动作，而不是一个看起来正常却发不出消息的输入框。
type StatusScreen struct {
	app   *app.App
	theme Theme

	mu sync.Mutex
	// installRun makes late progress from an earlier attempt harmless.
	installRun uint64
	// Optional per-screen backends make the asynchronous lifecycle testable.
	installBackend func(context.Context, func(runtime.InstallProgress)) error
	retryBackend   func()

	// installing 表示正在下载安装 Runtime。
	installing bool
	// progress 是安装进度。
	progress runtime.InstallProgress
	// installErr 是安装失败原因。
	installErr string
	// 更新托管组件与首次安装共用状态页，但生命周期分别记录。
	runtimeUpdating    bool
	runtimeUpdateError error
}

// NewStatusScreen 创建状态页。
func NewStatusScreen(a *app.App) *StatusScreen {
	return &StatusScreen{app: a, theme: LightTheme()}
}

// View 绘制状态页。
func (s *StatusScreen) View(c *ui.Context, theme Theme) {
	status := s.app.Status()
	failure := s.app.Failure()

	ui.Column(c).Fill().Grow(1).Center().Gap(16).Padding(32).Children(func() {
		if s.runtimeUpdateInProgress() {
			s.runtimeUpdateNotice(c, theme)
			return
		}
		if s.app.Starting() {
			s.connecting(c, theme)
			return
		}
		switch status {
		case app.StatusConnecting:
			s.connecting(c, theme)
		case app.StatusNotInstalled:
			s.notInstalled(c, theme)
		case app.StatusIncompatible:
			s.incompatible(c, theme, failure)
		case app.StatusFailed, app.StatusDisconnected:
			s.failed(c, theme, failure)
		}
		s.runtimeUpdateNotice(c, theme)
	})
}

// connecting 绘制连接中状态。
func (s *StatusScreen) connecting(c *ui.Context, theme Theme) {
	ui.Text(c, locales.StatusConnecting()).FontSize(bodyFontSize).TextColor(nrgba(theme.TextMuted))
}

// notInstalled 绘制未安装状态，提供安装入口。
func (s *StatusScreen) notInstalled(c *ui.Context, theme Theme) {
	ui.Text(c, locales.StatusRuntimeRequired()).FontSize(17).Bold().TextColor(nrgba(theme.Text))
	ui.Text(c, locales.StatusRuntimeRequiredBody()).
		FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)

	installing, progress, installErr := s.installState()
	if installing {
		s.installProgress(c, theme, progress)
		return
	}

	if installErr != "" {
		ui.Text(c, installErr).Selectable().FontSize(metaFontSize).TextColor(nrgba(theme.Danger)).TextAlign(ui.Center)
	}

	ui.Row(c).Gap(8).Children(func() {
		if actionCursor(ui.PrimaryButton(c, locales.ActionInstall()), true).Clicked() {
			s.install()
		}
		if actionCursor(ui.Button(c, locales.ActionInstalledRetry()), true).Clicked() {
			s.retry()
		}
	})
	ui.Text(c, locales.StatusRuntimeInstallHint()).
		FontSize(12).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
}

// installProgress 绘制下载进度。
func (s *StatusScreen) installProgress(c *ui.Context, theme Theme, progress runtime.InstallProgress) {
	label := installPhaseLabel(progress)
	ui.Text(c, label).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))

	if progress.Phase == runtime.InstallDownload && progress.Total > 0 {
		fraction := max(0, min(1, float32(progress.Downloaded)/float32(progress.Total)))
		ui.Box(c).Width(280).Height(4).Radius(2).
			Background(nrgba(theme.Border))
		ui.Box(c).Width(280 * fraction).Height(4).Radius(2).
			Background(nrgba(theme.Accent))
		ui.Text(c, fmt.Sprintf("%.0f%%", fraction*100)).
			FontSize(12).TextColor(nrgba(theme.TextMuted))
	}
}

// incompatible 绘制不兼容状态。
func (s *StatusScreen) incompatible(c *ui.Context, theme Theme, failure *app.Failure) {
	ui.Text(c, locales.StatusIncompatible()).FontSize(17).Bold().TextColor(nrgba(theme.Text))
	ui.Text(c, locales.StatusIncompatibleBody()).
		FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
	if failure != nil && failure.Message != "" {
		ui.Text(c, failure.Message).Selectable().FontSize(12).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
	}
	msg := locales.In(c.Locale())
	info := s.runtimeInfo(nil, msg)
	if info.Hint != "" {
		ui.Text(c, info.Hint).FillWidth().FontSize(metaFontSize).
			TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
	}
	ui.Row(c).Gap(8).Children(func() {
		if info.Action != nil && actionCursor(ui.PrimaryButton(c, info.ActionLabel).Disabled(info.ActionDisabled), !info.ActionDisabled).Clicked() {
			info.Action()
		}
		if actionCursor(ui.Button(c, msg.ActionRetry()), true).Clicked() {
			s.retry()
		}
	})
}

// failed 绘制连接失败状态。
func (s *StatusScreen) failed(c *ui.Context, theme Theme, failure *app.Failure) {
	ui.Text(c, locales.StatusConnectFailed()).FontSize(17).Bold().TextColor(nrgba(theme.Text))
	if failure != nil && failure.Message != "" {
		ui.Text(c, failure.Message).Selectable().FontSize(metaFontSize).TextColor(nrgba(theme.Danger)).TextAlign(ui.Center)
	}
	if actionCursor(ui.PrimaryButton(c, locales.In(c.Locale()).ActionRetry()), true).Clicked() {
		s.retry()
	}
}

// installState returns one consistent render snapshot.
func (s *StatusScreen) installState() (bool, runtime.InstallProgress, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.installing, s.progress, s.installErr
}

// install 启动 Runtime 安装。下载的超时独立于普通的 30 秒协议请求。
func (s *StatusScreen) install() {
	s.mu.Lock()
	if s.installing {
		s.mu.Unlock()
		return
	}
	s.installing = true
	s.installErr = ""
	s.progress = runtime.InstallProgress{}
	s.installRun++
	run := s.installRun
	s.mu.Unlock()
	s.app.NotifyChange()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		backend := s.installBackend
		if backend == nil {
			backend = func(ctx context.Context, progress func(runtime.InstallProgress)) error {
				installer := runtime.NewInstaller()
				installer.OnProgress = progress
				return installer.Install(ctx)
			}
		}
		err := backend(ctx, func(p runtime.InstallProgress) {
			s.mu.Lock()
			active := s.installing && s.installRun == run
			if active {
				s.progress = p
			}
			s.mu.Unlock()
			if active {
				s.app.NotifyChange()
			}
		})
		// A backend must not be able to publish progress after it has returned.
		s.mu.Lock()
		s.installRun++
		s.mu.Unlock()
		if err == nil {
			// Keep the install action disabled until reconnect has taken over.
			if s.retryBackend != nil {
				s.retryBackend()
			} else {
				s.connect()
			}
		}
		s.mu.Lock()
		s.installing = false
		if err != nil {
			s.installErr = err.Error()
		}
		s.mu.Unlock()
		s.app.NotifyChange()
	}()
}

// retry 重新连接 Runtime。
func (s *StatusScreen) retry() { go s.connect() }

func (s *StatusScreen) connect() {
	ctx := contextWithTimeout()
	defer ctx.cancel()
	if err := s.app.Connect(ctx.ctx); err != nil {
		return
	}
	restoreCtx := contextWithTimeout()
	defer restoreCtx.cancel()
	_ = s.app.Restore(restoreCtx.ctx)
}

// installPhaseLabel 把安装阶段翻译成用户能懂的动作。
func installPhaseLabel(p runtime.InstallProgress) string {
	switch p.Phase {
	case runtime.InstallDetecting:
		return locales.InstallDetecting()
	case runtime.InstallDownload:
		return locales.InstallDownloading()
	case runtime.InstallVerify:
		return locales.InstallVerifying()
	case runtime.InstallUnpack:
		return locales.InstallUnpacking()
	case runtime.InstallDone:
		return locales.InstallDone()
	}
	return locales.InstallPreparing()
}
