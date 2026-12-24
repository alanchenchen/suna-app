package ui

import (
	"context"
	"sync"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// StatusScreen 是必需的：Runtime 未安装或 protocol 不兼容时，用户必须看到
// 明确原因与下一步动作，而不是一个看起来正常却发不出消息的输入框。
type StatusScreen struct {
	app   *app.App
	theme Theme

	mu sync.Mutex
	// installRun makes late progress from an earlier attempt harmless.
	installRun uint64
	// Optional per-screen backends make the asynchronous lifecycle testable.
	installBackend func(context.Context, func(app.InstallProgress)) error
	retryBackend   func()

	// 安装/连接中的动效宠：与空态同一只，避免状态页显得像纯文本报错。
	pet *Pet
	// installing 表示正在下载安装 Runtime。
	installing bool
	// progress 是安装进度。
	progress app.InstallProgress
	// installErr 是安装失败原因。
	installErr string
	// 更新托管组件与首次安装共用状态页，但生命周期分别记录。
	runtimeUpdating    bool
	runtimeUpdateError error
}

func NewStatusScreen(a *app.App) *StatusScreen {
	return &StatusScreen{app: a, theme: LightTheme()}
}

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

func (s *StatusScreen) statusPet(c *ui.Context, theme Theme) {
	petHaloView(c, theme, s.pet)
}

// setPet 懒建宠物并切到给定表情；宠物状态与动画由 Pet 自身推进。
func (s *StatusScreen) setPet(c *ui.Context, state PetState) {
	if s.pet == nil {
		s.pet = NewPet(petSize)
	}
	s.pet.setStatusState(c, state)
}

func (s *StatusScreen) connecting(c *ui.Context, theme Theme) {
	s.setPet(c, PetThinking)
	ui.Column(c).AlignItems(ui.Center).Gap(14).Children(func() {
		s.statusPet(c, theme)
		ui.Text(c, locales.StatusConnecting()).Role(ui.RoleStatus).FontSize(17).Bold().TextColor(nrgba(theme.Text))
	})
}

func (s *StatusScreen) notInstalled(c *ui.Context, theme Theme) {
	installing, progress, installErr := s.installState()
	state := PetIdle
	if installing {
		state = PetWorking
	}
	s.setPet(c, state)
	ui.Column(c).AlignItems(ui.Center).Gap(8).MaxWidth(520).Children(func() {
		s.statusPet(c, theme)
		ui.Text(c, locales.StatusRuntimeRequired()).FontSize(20).Bold().TextColor(nrgba(theme.Text)).TextAlign(ui.Center)
		ui.Text(c, locales.StatusRuntimeRequiredBody()).
			FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)

		if installing {
			s.installProgress(c, theme, progress)
			return
		}

		if installErr != "" {
			ui.Text(c, installErr).Selectable().FontSize(metaFontSize).TextColor(nrgba(theme.Danger)).TextAlign(ui.Center)
		}

		ui.Row(c).Gap(8).Padding(8, 0, 0, 0).Children(func() {
			if actionCursor(ui.PrimaryButton(c, locales.ActionInstall()), true).Clicked() {
				s.install()
			}
			if actionCursor(ui.Button(c, locales.ActionInstalledRetry()), true).Clicked() {
				s.retry()
			}
		})
		ui.Text(c, locales.StatusRuntimeInstallHint()).
			FontSize(12).TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
	})
}

func (s *StatusScreen) installProgress(c *ui.Context, theme Theme, progress app.InstallProgress) {
	label := installPhaseLabel(progress)
	ui.Text(c, label).Role(ui.RoleStatus).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).Padding(6, 0, 0, 0)

	if progress.Phase == app.InstallDownload && progress.Total > 0 {
		fraction := max(0, min(1, float32(progress.Downloaded)/float32(progress.Total)))
		// 轨道与填充画在同一个 Box 里：两个 Stack 在同一 Column 里会上下排成两条。
		ui.Box(c).Width(280).Height(6).Role(ui.RoleNone).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(r, nrgba(theme.Border), 3)
			if fraction > 0 {
				r.W *= fraction
				p.Fill(r, nrgba(theme.Accent), 3)
			}
		})
		ui.Text(c, formatPercent(c.Locale(), float64(fraction))).
			FontSize(12).TextColor(nrgba(theme.TextMuted))
	}
}

func (s *StatusScreen) incompatible(c *ui.Context, theme Theme, failure *app.Failure) {
	s.setPet(c, PetIdle)
	ui.Column(c).AlignItems(ui.Center).Gap(8).MaxWidth(560).Children(func() {
		s.statusPet(c, theme)
		ui.Text(c, locales.StatusIncompatible()).FontSize(20).Bold().TextColor(nrgba(theme.Text)).TextAlign(ui.Center)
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
		ui.Row(c).Gap(8).Padding(8, 0, 0, 0).Children(func() {
			if info.Action != nil && actionCursor(ui.PrimaryButton(c, info.ActionLabel).Disabled(info.ActionDisabled), !info.ActionDisabled).Clicked() {
				info.Action()
			}
			if actionCursor(ui.Button(c, msg.ActionRetry()), true).Clicked() {
				s.retry()
			}
		})
	})
}

func (s *StatusScreen) failed(c *ui.Context, theme Theme, failure *app.Failure) {
	s.setPet(c, PetIdle)
	ui.Column(c).AlignItems(ui.Center).Gap(8).MaxWidth(520).Children(func() {
		s.statusPet(c, theme)
		ui.Text(c, locales.StatusConnectFailed()).FontSize(20).Bold().TextColor(nrgba(theme.Text)).TextAlign(ui.Center)
		if failure != nil && failure.Message != "" {
			ui.Text(c, failure.Message).Selectable().FontSize(metaFontSize).TextColor(nrgba(theme.Danger)).TextAlign(ui.Center)
		}
		if actionCursor(ui.PrimaryButton(c, locales.In(c.Locale()).ActionRetry()), true).Clicked() {
			s.retry()
		}
	})
}

// installState returns one consistent render snapshot.
func (s *StatusScreen) installState() (bool, app.InstallProgress, string) {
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
	s.progress = app.InstallProgress{}
	s.installRun++
	run := s.installRun
	s.mu.Unlock()
	s.app.NotifyChange()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		backend := s.installBackend
		if backend == nil {
			backend = func(ctx context.Context, progress func(app.InstallProgress)) error {
				return s.app.InstallRuntime(ctx, progress)
			}
		}
		err := backend(ctx, func(p app.InstallProgress) {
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
func installPhaseLabel(p app.InstallProgress) string {
	switch p.Phase {
	case app.InstallDetecting:
		return locales.InstallDetecting()
	case app.InstallDownload:
		return locales.InstallDownloading()
	case app.InstallVerify:
		return locales.InstallVerifying()
	case app.InstallUnpack:
		return locales.InstallUnpacking()
	case app.InstallDone:
		return locales.InstallDone()
	}
	return locales.InstallPreparing()
}
