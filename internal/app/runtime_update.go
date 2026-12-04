package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

const (
	runtimeUpdateCheckTimeout = 5 * time.Second
	runtimeUpdateExitTimeout  = 15 * time.Second
)

var (
	// ErrRuntimeUpdateUnavailable 表示无法证明目标/daemon 身份，或缺少公开能力。
	ErrRuntimeUpdateUnavailable = errors.New("managed Runtime update is unavailable")
	// ErrRuntimeUpdateBusy 表示还有其他客户端、在途操作或活跃会话。
	ErrRuntimeUpdateBusy = errors.New("Runtime is busy")
	// ErrRuntimeUpdateDeferred 表示未确认自然退出，安装器未替换二进制。
	ErrRuntimeUpdateDeferred = errors.New("managed Runtime update deferred: daemon exit not confirmed")
)

// RuntimeUpdatePhase 表示托管更新的阶段；零值表示没有更新在执行。
type RuntimeUpdatePhase string

const (
	RuntimeUpdateChecking     RuntimeUpdatePhase = "checking"
	RuntimeUpdateWaiting      RuntimeUpdatePhase = "waiting"
	RuntimeUpdateInstalling   RuntimeUpdatePhase = "installing"
	RuntimeUpdateReconnecting RuntimeUpdatePhase = "reconnecting"
)

// RuntimeUpdateState 是 UI 的进度快照；Phase 非空时禁用新操作。
type RuntimeUpdateState struct {
	Phase   RuntimeUpdatePhase
	Install runtime.InstallProgress
}

// RuntimeUpdate 返回更新进度，通过既有 SetOnChange 通知变化。
func (a *App) RuntimeUpdate() RuntimeUpdateState {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.update
}

func (a *App) setRuntimeUpdate(state RuntimeUpdateState) {
	a.mu.Lock()
	a.update = state
	a.mu.Unlock()
	a.notify()
}

type runtimeProcess interface {
	MatchesExecutable(string, os.FileInfo) bool
	Exited() (bool, error)
	Wait(context.Context) error
	Close()
}

func observeRuntimeProcess(pid int) (runtimeProcess, error) {
	p, err := runtime.ObserveProcess(pid)
	if err != nil {
		return nil, err
	}
	return p, nil
}

type runtimeSelection struct {
	binary             string
	managed            os.FileInfo
	managedDir         os.FileInfo
	diskVersion        string
	pid                int
	process            runtimeProcess
	imageVerified      bool
	connectionVerified bool
	exited             bool
	cancelExit         context.CancelFunc
}

func managedRuntimeFiles(binary string) (file, dir os.FileInfo) {
	if !runtime.IsManagedUpdateTarget(binary) {
		return nil, nil
	}
	// 不把指向外部的链接当作托管文件或目录。Windows Lstat 会延迟读取 file ID，
	// 立即固定它，避免事后比较时原 FileInfo 反而查询到替换后的文件。
	dir, err := os.Lstat(filepath.Dir(binary))
	if err != nil || !dir.IsDir() || !os.SameFile(dir, dir) {
		return nil, nil
	}
	file, err = os.Lstat(binary)
	if err != nil || !file.Mode().IsRegular() || !os.SameFile(file, file) {
		return nil, nil
	}
	return file, dir
}

func (s runtimeSelection) stillManaged() bool {
	if s.managed == nil {
		return false
	}
	file, dir := managedRuntimeFiles(s.binary)
	return file != nil && os.SameFile(s.managedDir, dir) && os.SameFile(s.managed, file) &&
		file.Size() == s.managed.Size() && file.ModTime().Equal(s.managed.ModTime())
}

func (s runtimeSelection) matchesLiveExecutable() bool {
	return s.process != nil && s.process.MatchesExecutable(s.binary, s.managed) && s.stillManaged()
}

func (s runtimeSelection) daemonVerified(status Status, conn *runtime.Conn) bool {
	if !s.imageVerified {
		return false
	}
	switch status {
	case StatusReady:
		return s.connectionVerified && conn != nil && !connectionClosed(conn)
	case StatusIncompatible:
		// 不兼容时无可用 socket，只能依赖 Launch PID 的在世镜像证明。
		return conn == nil
	default:
		return false
	}
}

func (s runtimeSelection) close() {
	if s.process != nil {
		s.process.Close()
	}
}

// recordRuntimeSelection 与 Close 交接观察资源，不让失败的 Launch 复用旧 PID。
func (a *App) recordRuntimeSelection(selected runtimeSelection) bool {
	a.mu.Lock()
	if a.life.Err() != nil {
		a.mu.Unlock()
		selected.close()
		return false
	}
	previous := a.selection
	if previous.cancelExit != nil {
		previous.cancelExit()
	}
	a.selection = selected
	a.mu.Unlock()
	previous.close()
	return true
}

// watchIncompatibleRuntimeExit 只在连接不兼容时等待已知 PID 自然退出；
// 选择更换或 App 关闭即取消，UI 不必在每帧查询进程。不启动 daemon 探测。
// 调用方持有 gate。
func (a *App) watchIncompatibleRuntimeExit() {
	a.mu.RLock()
	selected := a.selection
	a.mu.RUnlock()
	if !runtime.RuntimeUpgradeNeeded(selected.diskVersion, a.pairedRuntimeTag) || !selected.imageVerified {
		return
	}
	exited, err := selected.process.Exited()
	if err != nil {
		return
	}
	a.mu.Lock()
	if a.life.Err() != nil {
		a.mu.Unlock()
		return
	}
	if exited {
		a.selection.exited = true
		a.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(a.life)
	a.selection.cancelExit = cancel
	a.mu.Unlock()
	go func() {
		defer cancel()
		if selected.process.Wait(ctx) != nil {
			return
		}
		a.mu.Lock()
		current := ctx.Err() == nil
		if current {
			a.selection.exited = true
		}
		a.mu.Unlock()
		if current {
			a.notify()
		}
	}()
}

// AppRestartBlocked 只判断本 App 控制的任务或待答卡片；观察者不阻止 App 更新。
func (a *App) AppRestartBlocked() bool {
	return a.Timeline().OwnWorkPending()
}

// RuntimeNeedsCompanion 只为 App 更新提示读取已验证的连接版本，不授权安装。
func (a *App) RuntimeNeedsCompanion(tag string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.hello != nil && a.selection.daemonVerified(a.status, a.conn) &&
		runtime.RuntimeUpgradeNeeded(a.hello.RuntimeVersion, tag)
}

// PairedRuntimeTag 返回当前 App 版本验收过的 Runtime 版本；未读到为空。
//
// 只用于展示与自动升级判断；缺失时调用方保留现状。
func (a *App) PairedRuntimeTag() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.pairedRuntimeTag
}

// RuntimeUpgradeAvailable 在不兼容页用磁盘版本判断是否有恢复路径。
func (a *App) RuntimeUpgradeAvailable() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return runtime.RuntimeUpgradeNeeded(a.selection.diskVersion, a.pairedRuntimeTag)
}

func updateCandidate(status Status, conn *runtime.Conn, hello *protocol.HelloResult, selected runtimeSelection, tag string) bool {
	if !selected.daemonVerified(status, conn) {
		return false
	}
	switch status {
	case StatusReady:
		// 先看握手版本；安装器在下载及替换前独立校验磁盘版本，避免降级。
		return hello != nil && runtime.RuntimeUpgradeNeeded(hello.RuntimeVersion, tag) &&
			hello.Catalog.HasMethod(protocol.MethodDaemonStatus) && hello.Catalog.HasMethod(protocol.MethodSessionList)
	case StatusIncompatible:
		return selected.exited && runtime.RuntimeUpgradeNeeded(selected.diskVersion, tag)
	default:
		return false
	}
}

// CanUpdateRuntime 只读缓存状态，不查询文件、进程或 RPC。提交时会重新验证
// 选中的安装与进程；Ready 仍可能因为其他客户端或活动而拒绝更新。
func (a *App) CanUpdateRuntime() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.life.Err() == nil && !a.starting && a.update.Phase == "" && updateCandidate(a.status, a.conn, a.hello, a.selection, a.pairedRuntimeTag)
}

// UpdateRuntime 只替换此次连接原先选定的托管安装。保持连接直到安装包准备完毕；
// 一旦主动断开，即使更新失败也用独立期限恢复连接与选中的会话。
func (a *App) UpdateRuntime(ctx context.Context) error {
	return a.updateRuntime(ctx, false)
}

func (a *App) updateRuntime(ctx context.Context, startup bool) (retErr error) {
	a.mu.Lock()
	if a.update.Phase != "" || (!startup && a.starting) {
		a.mu.Unlock()
		return ErrRuntimeUpdateBusy
	}
	a.update = RuntimeUpdateState{Phase: RuntimeUpdateChecking}
	a.mu.Unlock()
	a.notify()
	defer a.setRuntimeUpdate(RuntimeUpdateState{})

	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	a.mu.RLock()
	status, conn, hello, selected, sessions, tl := a.status, a.conn, a.hello, a.selection, a.sessions, a.timeline
	a.mu.RUnlock()
	stillSelected := func() bool {
		return a.discoverRuntime() == selected.binary && selected.stillManaged()
	}
	// 握手未通过时，无法用当前连接确认 daemon 的身份和忙闲，不能自动替换。
	// 自动配套只在成功握手的连接上执行；不兼容时由状态页提供明确的恢复操作。
	if (startup && status != StatusReady) || !updateCandidate(status, conn, hello, selected, a.pairedRuntimeTag) || !stillSelected() {
		return ErrRuntimeUpdateUnavailable
	}
	if status == StatusReady {
		if !selected.matchesLiveExecutable() {
			return ErrRuntimeUpdateUnavailable
		}
		if timelineBusy(tl) {
			return ErrRuntimeUpdateBusy
		}
		if startup {
			// 忙碌时在下载前就跳过；真正替换前仍会独占写端、重新检查并确认退出。
			checkCtx, cancel := context.WithTimeout(ctx, runtimeUpdateCheckTimeout)
			err := checkRuntimeIdle(func(method string, params, out any) error {
				return conn.CallInto(checkCtx, method, params, out)
			}, selected.pid, sessions.CurrentID())
			cancel()
			if err != nil {
				return err
			}
		}
	} else if exited, err := selected.process.Exited(); err != nil || !exited {
		return ErrRuntimeUpdateUnavailable
	}

	disconnected, installed := false, false
	defer func() {
		// 未主动断开且未安装成功（如下载失败、忙碌），不接管原 watcher。
		if !disconnected && !installed {
			return
		}
		if a.life.Err() != nil {
			if retErr == nil {
				retErr = errAppClosed
			}
			return
		}
		a.setRuntimeUpdate(RuntimeUpdateState{Phase: RuntimeUpdateReconnecting})
		if status == StatusIncompatible {
			a.setStatus(StatusConnecting, nil)
		}
		reconnectCtx, cancel := context.WithTimeout(a.life, reconnectAttemptTimeout)
		defer cancel()
		version := ""
		if installed {
			version = a.pairedRuntimeTag
		}
		conn, err := a.connectSelected(reconnectCtx, selected.binary, version)
		if err != nil {
			a.failFrom(err)
			retErr = errors.Join(retErr, fmt.Errorf("reconnect Runtime: %w", err))
			return
		}
		a.startConnectionWatch(conn)
	}()

	beforeReplace := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !stillSelected() {
			return ErrRuntimeUpdateUnavailable
		}
		if status == StatusReady {
			a.setRuntimeUpdate(RuntimeUpdateState{Phase: RuntimeUpdateChecking})
			if err := a.quiesceRuntimeForUpdate(ctx, conn, selected, sessions.CurrentID(), tl); err != nil {
				return err
			}
			disconnected = true
			a.setRuntimeUpdate(RuntimeUpdateState{Phase: RuntimeUpdateWaiting})
			waitCtx, cancel := context.WithTimeout(ctx, a.updateExitLimit)
			err := selected.process.Wait(waitCtx)
			cancel()
			if err != nil {
				return fmt.Errorf("%w: %w", ErrRuntimeUpdateDeferred, err)
			}
		}
		a.setRuntimeUpdate(RuntimeUpdateState{Phase: RuntimeUpdateInstalling, Install: runtime.InstallProgress{Phase: runtime.InstallUnpack}})
		// 仅确认已知 PID 已退出；不能阻止无关客户端并发启动另一进程。
		exited, err := selected.process.Exited()
		if err != nil || !exited {
			return ErrRuntimeUpdateDeferred
		}
		if !stillSelected() {
			return ErrRuntimeUpdateUnavailable
		}
		if a.life.Err() != nil {
			return errAppClosed
		}
		return ctx.Err()
	}
	if err := a.installUpdate(ctx, func(progress runtime.InstallProgress) {
		a.setRuntimeUpdate(RuntimeUpdateState{Phase: RuntimeUpdateInstalling, Install: progress})
	}, beforeReplace); err != nil {
		return fmt.Errorf("update managed Runtime: %w", err)
	}
	installed = true
	return nil
}

func (a *App) quiesceRuntimeForUpdate(ctx context.Context, conn *runtime.Conn, selected runtimeSelection, currentID string, tl *timeline.Timeline) error {
	// 除了 gate，短暂独占写端：Controller 和部分设置 RPC 不经过 gate。
	// 只有检查成功才断 socket，所以忙碌时原连接和选择保持不变。
	checkCtx, cancel := context.WithTimeout(ctx, runtimeUpdateCheckTimeout)
	defer cancel()
	err := conn.QuiesceForProcessExit(checkCtx, func(call func(string, any, any) error) error {
		if timelineBusy(tl) {
			return ErrRuntimeUpdateBusy
		}
		if err := checkRuntimeIdle(call, selected.pid, currentID); err != nil {
			return err
		}
		if !selected.matchesLiveExecutable() || a.discoverRuntime() != selected.binary {
			return ErrRuntimeUpdateUnavailable
		}
		if timelineBusy(tl) {
			return ErrRuntimeUpdateBusy
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, runtime.ErrConnectionBusy) {
			return fmt.Errorf("%w: %w", ErrRuntimeUpdateBusy, err)
		}
		return err // socket 如已断开，仍由原 watcher 恢复。
	}

	// watcher 被 gate 阻塞直到我们取消它；保留原 Store/Timeline 作为重连选择来源。
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	a.mu.Lock()
	a.conn, a.hello, a.control = nil, nil, nil
	a.mu.Unlock()
	a.setStatus(StatusConnecting, nil)
	return nil
}

func installRuntimeUpdate(ctx context.Context, onProgress func(runtime.InstallProgress), beforeReplace func() error) error {
	installer := runtime.NewInstaller()
	installer.OnProgress = onProgress
	return installer.Update(ctx, beforeReplace)
}

func verifyRuntimeConnection(ctx context.Context, conn *runtime.Conn, pid int) bool {
	checkCtx, cancel := context.WithTimeout(ctx, runtimeUpdateCheckTimeout)
	defer cancel()
	var daemon protocol.DaemonStatusResult
	return conn.CallInto(checkCtx, protocol.MethodDaemonStatus, nil, &daemon) == nil && matchesDaemonPID(daemon, pid)
}

func matchesDaemonPID(daemon protocol.DaemonStatusResult, pid int) bool {
	return pid > 0 && daemon.PID == pid
}

// 使用指针区分缺失字段与 0、空列表与 null；不从不完整的旧协议推断空闲。
func checkRuntimeIdle(call func(string, any, any) error, pid int, currentID string) error {
	var list struct {
		Sessions []struct {
			ID          string                 `json:"id"`
			Status      protocol.SessionStatus `json:"status"`
			ClientCount *int                   `json:"client_count"`
		} `json:"sessions"`
	}
	if err := call(protocol.MethodSessionList, protocol.SessionListParams{}, &list); err != nil {
		return fmt.Errorf("check Runtime sessions: %w", err)
	}
	if list.Sessions == nil {
		return fmt.Errorf("%w: missing session catalog", ErrRuntimeUpdateUnavailable)
	}
	attached := currentID == ""
	for _, session := range list.Sessions {
		wantClients := 0
		if session.ID != "" && session.ID == currentID && !attached {
			wantClients = 1
			attached = true
		}
		if session.ID == "" || session.ClientCount == nil || *session.ClientCount < 0 {
			return fmt.Errorf("%w: incomplete session state", ErrRuntimeUpdateUnavailable)
		}
		if session.Status != protocol.SessionStatusIdle || *session.ClientCount != wantClients {
			return fmt.Errorf("%w: session running or attached elsewhere", ErrRuntimeUpdateBusy)
		}
	}
	if !attached {
		return fmt.Errorf("%w: selected session missing", ErrRuntimeUpdateUnavailable)
	}
	var daemon protocol.DaemonStatusResult
	if err := call(protocol.MethodDaemonStatus, struct{}{}, &daemon); err != nil {
		return fmt.Errorf("check Runtime daemon: %w", err)
	}
	if daemon.State != protocol.DaemonReady || !matchesDaemonPID(daemon, pid) || daemon.Connections < 1 || daemon.AgentStatus == "" {
		return fmt.Errorf("%w: daemon identity or state is unknown", ErrRuntimeUpdateUnavailable)
	}
	if daemon.Connections != 1 || daemon.AgentStatus != "idle" {
		return fmt.Errorf("%w: daemon has other clients or active work", ErrRuntimeUpdateBusy)
	}
	return nil
}

func timelineBusy(tl *timeline.Timeline) bool {
	if tl.Run().Active() || tl.Interaction() != nil {
		return true
	}
	compact := tl.Compact()
	return compact != nil && (compact.State == "preparing" || (compact.State == "ready" && compact.Wait != ""))
}
