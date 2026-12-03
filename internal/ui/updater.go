package ui

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"github.com/alanchenchen/suna-app/internal/version"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// UpdateState 是自更新的当前状态。
type UpdateState uint8

const (
	UpdateIdle UpdateState = iota
	UpdateChecking
	UpdateAvailable
	UpdateDownloading
	UpdateReady
	UpdateFailed
	UpdateRestarting
)

// updateBackend keeps the MyGo boundary replaceable without contacting a feed
// or relaunching the application in tests. It is immutable after construction.
type updateBackend struct {
	check    func(context.Context) (*mygo.Update, string, error)
	install  func(context.Context, *mygo.Update, func(int64, int64)) error
	relaunch func(...string)
	// enabled 报告此安装能否在应用内更新；nil 时视为可以（测试注入）。
	enabled func() bool
}

func mygoUpdateBackend() updateBackend {
	return updateBackend{
		check: func(ctx context.Context) (*mygo.Update, string, error) {
			return checkAppUpdate(ctx, githubAppUpdateSource{}, checkMyGoWithSource)
		},
		install: func(ctx context.Context, update *mygo.Update, progress func(int64, int64)) error {
			return update.Install(ctx, progress)
		},
		relaunch: mygo.App.Relaunch,
		enabled:  mygo.Updater.Enabled,
	}
}

type updateSnapshot struct {
	state       UpdateState
	version     string
	runtimeHint string // 未签名，仅用于展示。
	progress    float64
	err         string
}

type updateCheckResult uint8

const (
	updateCheckNone updateCheckResult = iota // 可用更新由共享的 UpdateBanner 展示。
	updateCheckUpToDate
	updateCheckDisabled
	updateCheckFailed
)

// updateCheck 让手动检查复用正在进行的启动检查；关闭 done 后才读取结果。
type updateCheck struct {
	done   chan struct{}
	result updateCheckResult
}

// Updater 管理 App 自身的更新，独立于 Runtime 更新。
type Updater struct {
	mu sync.RWMutex
	updateSnapshot
	checking   *updateCheck
	update     *mygo.Update
	backend    updateBackend
	installSeq uint64

	// 仅在绘制时查询当前 Runtime，不影响下载、安装、重启参数或 Runtime 生命周期。
	runtimeNeedsCompanion func(tag string) bool
}

// NewUpdater 连接 App 更新与 Runtime 提示展示；传 nil 时不显示配套提示。
func NewUpdater(runtimeNeedsCompanion func(tag string) bool) *Updater {
	return &Updater{backend: mygoUpdateBackend(), runtimeNeedsCompanion: runtimeNeedsCompanion}
}

func (u *Updater) snapshot() updateSnapshot {
	u.mu.RLock()
	defer u.mu.RUnlock()
	return u.updateSnapshot
}

func (u *Updater) State() UpdateState { return u.snapshot().state }

// Enabled 报告此安装能否在应用内更新：开发构建、未签名的构建或
// 不可写的安装位置都不能，此时不应提供检查按钮。
func (u *Updater) Enabled() bool {
	if u.backend.enabled == nil {
		return true
	}
	return u.backend.enabled()
}
func (u *Updater) Version() string   { return u.snapshot().version }
func (u *Updater) Progress() float64 { return u.snapshot().progress }
func (u *Updater) Error() string     { return u.snapshot().err }

func notifyUpdate(onChange func()) {
	if onChange != nil {
		onChange()
	}
}

// Check 在启动时静默检查；调用方管理 context，已是最新、禁用和失败均不提示。
func (u *Updater) Check(ctx context.Context, onChange func()) {
	if check, started := u.beginCheck(); started {
		u.runCheck(ctx, check, onChange)
	}
}

// beginCheck 串行检查；返回正在进行的检查，但不能覆盖待安装的更新。
// 手动检查在按钮事件里占位，避免启动检查在后台任务开始前完成后又请求一次 feed。
func (u *Updater) beginCheck() (*updateCheck, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state != UpdateIdle {
		return u.checking, false
	}
	u.checking = &updateCheck{done: make(chan struct{})}
	u.state = UpdateChecking
	return u.checking, true
}

func (u *Updater) runCheck(ctx context.Context, checking *updateCheck, onChange func()) {
	notifyUpdate(onChange)

	update, runtimeHint, err := u.backend.check(ctx)
	u.mu.Lock()
	u.state = UpdateIdle
	switch {
	case errors.Is(err, mygo.ErrUpdatesDisabled):
		checking.result = updateCheckDisabled
	case err != nil:
		checking.result = updateCheckFailed
	case update == nil:
		checking.result = updateCheckUpToDate
	default:
		u.update = update
		u.version = update.Version
		u.runtimeHint = runtimeHint
		u.state = UpdateAvailable
	}
	u.checking = nil
	close(checking.done)
	u.mu.Unlock()
	notifyUpdate(onChange)
}

func (c *updateCheck) wait(ctx context.Context) updateCheckResult {
	select {
	case <-c.done:
		return c.result
	case <-ctx.Done():
		return updateCheckFailed
	}
}

type appInstall struct {
	update *mygo.Update
	seq    uint64
}

// beginInstall 在点击时占位，防止下载协程开始前同一窗口接受发送或重复安装。
func (u *Updater) beginInstall() (appInstall, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.update == nil || (u.state != UpdateAvailable && u.state != UpdateFailed) {
		return appInstall{}, false
	}
	u.installSeq++
	u.state, u.progress, u.err = UpdateDownloading, 0, ""
	return appInstall{u.update, u.installSeq}, true
}

// runInstall 验签并安装 App；成功后单独检查是否适合重启。
func (u *Updater) runInstall(ctx context.Context, job appInstall, onChange func(), canRestart func() bool) {
	err := u.backend.install(ctx, job.update, func(downloaded, total int64) {
		if total <= 0 {
			return
		}
		progress := float64(downloaded) / float64(total)
		if progress < 0 {
			progress = 0
		} else if progress > 1 {
			progress = 1
		}
		u.mu.Lock()
		if u.state != UpdateDownloading || u.installSeq != job.seq {
			u.mu.Unlock()
			return
		}
		u.progress = progress
		u.mu.Unlock()
		notifyUpdate(onChange)
	})
	restart := err == nil && canRestart()
	u.mu.Lock()
	switch {
	case err != nil:
		u.state, u.err = UpdateFailed, err.Error()
	case restart:
		// 下载与重启之间不放开新任务入口；系统实际开始退出时仍复查。
		u.state = UpdateRestarting
	default:
		u.state = UpdateReady
	}
	u.mu.Unlock()
	notifyUpdate(onChange)
	if restart {
		u.relaunch(job.update.Version)
	}
}

// restart 仅交接 App 版本；新进程从验签后的构建读取配套版本。
func (u *Updater) restart() {
	u.mu.Lock()
	if u.state != UpdateReady || u.update == nil {
		u.mu.Unlock()
		return
	}
	version := u.update.Version
	u.state = UpdateRestarting
	u.mu.Unlock()
	u.relaunch(version)
}

func (u *Updater) relaunch(version string) {
	u.backend.relaunch("--suna-app-update=" + version)
}

func (u *Updater) cancelRestart() {
	u.mu.Lock()
	if u.state == UpdateRestarting {
		u.state = UpdateReady
	}
	u.mu.Unlock()
}

func (u *Updater) blocksNewWork() bool {
	s := u.State()
	return s == UpdateDownloading || s == UpdateRestarting
}

// UpdateBanner 绘制更新提示条。使用一致的快照避免跨状态读取。
func UpdateBanner(c *ui.Context, theme Theme, u *Updater, onInstall func()) {
	if u == nil {
		return
	}
	u.updateBanner(c, theme, u.snapshot(), onInstall)
}

func (u *Updater) updateBanner(c *ui.Context, theme Theme, s updateSnapshot, onInstall func()) {
	msg := locales.In(c.Locale())
	switch s.state {
	case UpdateAvailable, UpdateFailed:
		label, action := msg.UpdateAvailable(s.version), msg.ActionInstallRestart()
		if s.state == UpdateFailed {
			label, action = label+" · "+msg.McpError(), msg.ActionRetry()
		}
		hint := ""
		if s.runtimeHint != "" && u.runtimeNeedsCompanion != nil && u.runtimeNeedsCompanion(s.runtimeHint) {
			hint = msg.AppUpdateRuntimeCompanion(s.runtimeHint)
		}
		ui.Column(c).FillWidth().Padding(8, 12).Radius(8).
			Background(nrgba(theme.AccentSoft)).Gap(4).Children(func() {
			ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(metaFontSize).TextColor(nrgba(theme.Text)).Grow(1)
				if actionCursor(ui.Button(c, action).Disabled(onInstall == nil), onInstall != nil).Clicked() {
					onInstall()
				}
			})
			if hint != "" {
				ui.Text(c, hint).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
		})
	case UpdateDownloading:
		ui.Row(c).FillWidth().Padding(8, 12).Radius(8).
			Background(nrgba(theme.AccentSoft)).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, msg.UpdateDownloading()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
			ui.Text(c, formatPercent(s.progress)).FontSize(metaFontSize).
				TextColor(nrgba(theme.TextFaint))
		})
	case UpdateRestarting:
		ui.Text(c, msg.UpdateReady()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	case UpdateReady:
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, msg.UpdateReady()).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).Grow(1)
			if actionCursor(ui.Button(c, msg.ActionRestartApp()).Disabled(onInstall == nil), onInstall != nil).Clicked() {
				onInstall()
			}
		})
	}
}

// formatPercent 把 0..1 格式化成百分比。
func formatPercent(v float64) string {
	if v <= 0 {
		return "0%"
	}
	if v >= 1 {
		return "100%"
	}
	return strconv.Itoa(int(v*100)) + "%"
}

// CurrentVersion 返回当前 App 版本，供设置页展示。
func CurrentVersion() string { return version.Current() }
