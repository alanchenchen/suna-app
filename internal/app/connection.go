package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/internal/version"
)

var (
	errNotInstalled = errors.New("runtime is not installed")
	errNotConnected = errors.New("runtime is not connected")
	errAppClosed    = errors.New("app is closed")
)

// lockOperation 串行化跨层变更；RPC 同时受调用方和 App 生命周期约束。
// Close 不获取 gate，否则等待 RPC 时无法关 socket 解阻塞。
func (a *App) lockOperation(ctx context.Context) (context.Context, func(), error) {
	if a.life.Err() != nil {
		return nil, nil, errAppClosed
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.life, cancel)
	cleanup := func() { stop(); cancel() }
	select {
	case a.gate <- struct{}{}:
	case <-ctx.Done():
		cleanup()
		if a.life.Err() != nil {
			return nil, nil, errAppClosed
		}
		return nil, nil, ctx.Err()
	}
	unlock := func() { <-a.gate; cleanup() }
	if a.life.Err() != nil {
		unlock()
		return nil, nil, errAppClosed
	}
	if err := ctx.Err(); err != nil {
		unlock()
		return nil, nil, err
	}
	return ctx, unlock, nil
}

// Connect 发现并连接 Runtime，以 catalog 声明的能力读取配置。初次启动的最近会话由
// Restore 恢复；手动重连与自动重连一样恢复当前选择，不被随后调用的 Restore 覆盖。
func (a *App) Connect(ctx context.Context) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()

	a.mu.Lock()
	if a.conn != nil && !connectionClosed(a.conn) {
		a.mu.Unlock()
		return nil
	}
	if a.watchCancel != nil {
		a.watchCancel()
		a.watchCancel = nil
	}
	a.conn, a.hello, a.control = nil, nil, nil
	a.mu.Unlock()

	a.setStatus(StatusConnecting, nil)
	conn, err := a.connectOnce(ctx)
	if err != nil {
		a.failFrom(err)
		return err
	}
	a.startConnectionWatch(conn)
	return nil
}

// startConnectionWatch 由持有 gate 的连接操作调用。
func (a *App) startConnectionWatch(conn *runtime.Conn) {
	watchCtx, cancel := context.WithCancel(a.life)
	a.watchCancel = cancel
	go func() {
		defer cancel()
		a.watchConnection(watchCtx, conn)
	}()
}

// connectOnce 构建临时连接并恢复权威快照；完整成功前不发布配置、Store、Timeline 或 Controller。
// 调用方持有 gate，所以正在恢复的连接不会与会话切换或另一次连接交错。
func (a *App) connectOnce(ctx context.Context) (*runtime.Conn, error) {
	return a.connectSelected(ctx, "", "")
}

// 更新后的重连只允许原托管路径，不会因 PATH 变化启动外部 Runtime。
func (a *App) connectSelected(ctx context.Context, requiredBinary, requiredVersion string) (*runtime.Conn, error) {
	a.mu.RLock()
	endpoint, previous := a.endpointOverride, a.sessions
	closed := a.life.Err() != nil
	a.mu.RUnlock()
	if closed {
		return nil, errAppClosed
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !a.recordRuntimeSelection(runtimeSelection{}) {
		return nil, errAppClosed
	}
	var selected runtimeSelection
	if endpoint == "" || requiredBinary != "" {
		binary := a.discoverRuntime()
		file, dir := managedRuntimeFiles(binary)
		selected = runtimeSelection{binary: binary, managed: file, managedDir: dir}
		if requiredBinary != "" && (binary != requiredBinary || selected.managed == nil) {
			return nil, ErrRuntimeUpdateUnavailable
		}
		if binary == "" {
			return nil, &runtime.Error{Kind: runtime.ErrNotInstalled, Err: errNotInstalled}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		serve, err := a.launchRuntime(ctx, binary)
		if selected.managed != nil && err == nil && serve.PID > 0 {
			selected.pid = serve.PID
			var observeErr error
			selected.process, observeErr = a.observeRuntime(serve.PID)
			// serve 可能复用外部 daemon。必须趁原进程还运行时证明镜像，不能在退出后补做。
			selected.imageVerified = observeErr == nil && selected.matchesLiveExecutable()
		}
		// 保留握手失败前的观察；旧版无 PID 或不支持的启动响应不能用于证明退出。
		if !a.recordRuntimeSelection(selected) {
			return nil, errAppClosed
		}
		if err != nil {
			return nil, err
		}
		endpoint = serve.TCPEndpoint
	}

	conn, hello, err := runtime.Dial(ctx, endpoint, "Suna", version.Current())
	if err != nil {
		// 仅在握手不兼容时读磁盘版本，为显式恢复入口提供信息。
		var mismatch *runtime.Error
		if errors.As(err, &mismatch) && mismatch.Kind == runtime.ErrIncompatible && selected.imageVerified && a.pairedRuntimeTag != "" {
			if diskVersion, probeErr := a.readRuntimeVersion(ctx, selected.binary); probeErr == nil && selected.stillManaged() {
				a.mu.Lock()
				if a.life.Err() == nil {
					a.selection.diskVersion = diskVersion
				}
				a.mu.Unlock()
			}
		}
		return nil, err
	}
	if requiredVersion != "" && hello.RuntimeVersion != requiredVersion {
		_ = conn.Close()
		return nil, &runtime.Error{Kind: runtime.ErrUnavailable, Err: fmt.Errorf("runtime handshake reported %q after installing %s", hello.RuntimeVersion, requiredVersion)}
	}
	// 恢复失败或关闭时必须释放临时 socket，不占用 Runtime 的 client_count。
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	published := false
	defer func() {
		if !published {
			stop()
			_ = conn.Close()
		}
	}()

	sessions := session.New(conn)
	tl := timeline.New()
	control := timeline.NewController(conn, tl)
	// config.state 可能在连接尚未发布时到达。暂存在本次尝试，避免丢失推送，
	// 也不让失败的尝试或旧连接污染其他连接的快照。
	var stagedConfig *protocol.ConfigParams // 受 a.mu 保护。
	a.wireConnection(conn, sessions, tl, func(config *protocol.ConfigParams) {
		a.mu.Lock()
		current := a.conn == conn && a.life.Err() == nil
		if current {
			a.config = config
		} else if !published {
			stagedConfig = config
		}
		a.mu.Unlock()
		if current {
			a.notify()
		}
	})

	// 只在 catalog 声明时取一次完整配置，不在首次 Connect 提前查询会话。
	// nil 快照表示未知；成功返回的完整快照即使没有模型也不能当成未知。
	var config, beforeGet *protocol.ConfigParams
	if hello.Catalog.HasMethod(protocol.MethodConfigGet) {
		a.mu.RLock()
		beforeGet = stagedConfig
		a.mu.RUnlock()
		config, err = readConnectionConfig(ctx, conn)
		if err != nil {
			return nil, err
		}
	}

	if previous != nil {
		// 保留用户选择，包括正在运行的会话和刻意留空。只有启动恢复尚未完成时
		// 才沿用启动规则，处理首次 Connect 与 Restore 之间断线的情况。
		if err := sessions.Refresh(ctx); err != nil {
			return nil, err
		}
		id := previous.CurrentID()
		if id == "" && a.restoreRecent && requiredBinary == "" {
			id = sessions.RecentID()
		}
		if id != "" {
			if err := attachSnapshot(ctx, sessions, tl, id); err != nil {
				return nil, err
			}
		}
	}

	// 在同一 socket 验证 Launch PID，失败仅禁用托管更新，不阻止兼容连接发布。
	if selected.imageVerified && hello.Catalog.HasMethod(protocol.MethodDaemonStatus) {
		selected.connectionVerified = verifyRuntimeConnection(ctx, conn, selected.pid) && selected.matchesLiveExecutable()
	}

	a.mu.Lock()
	switch {
	case a.life.Err() != nil:
		err = errAppClosed
	case !stop() || ctx.Err() != nil:
		err = ctx.Err() // 回调只能因 ctx 取消而开始。
	case connectionClosed(conn):
		err = errNotConnected
	default:
		a.conn, a.hello = conn, &hello
		a.selection.connectionVerified = selected.connectionVerified
		a.sessions, a.timeline, a.control = sessions, tl, control
		// 请求在途时收到的完整推送优先，不用读取响应覆盖它。
		if stagedConfig != beforeGet {
			config = stagedConfig
		}
		a.config, stagedConfig = config, nil
		a.status, a.failure = StatusReady, nil
		// Updating before the first Restore must not consume recent-session recovery.
		a.restoreRecent = previous == nil || (requiredBinary != "" && a.restoreRecent)
		published = true
	}
	a.mu.Unlock()
	if !published {
		return nil, err
	}
	a.notify()
	return conn, nil
}

func (a *App) failFrom(err error) {
	status := StatusFailed
	retryable := true
	var runtimeErr *runtime.Error
	if errors.As(err, &runtimeErr) {
		switch runtimeErr.Kind {
		case runtime.ErrNotInstalled:
			status, retryable = StatusNotInstalled, false
		case runtime.ErrIncompatible:
			status, retryable = StatusIncompatible, false
			a.watchIncompatibleRuntimeExit()
		}
	}
	a.setStatus(status, &Failure{Status: status, Message: err.Error(), Retryable: retryable})
}

func connectionClosed(conn *runtime.Conn) bool {
	select {
	case <-conn.Closed():
		return true
	default:
		return false
	}
}

// Close 永久结束 App 生命周期且断开当前连接，不向 Runtime 取消 run。
func (a *App) Close() error {
	a.mu.Lock()
	a.cancelLife()
	conn, selected := a.conn, a.selection
	a.conn, a.hello, a.control = nil, nil, nil
	a.selection = runtimeSelection{}
	a.status, a.failure = StatusDisconnected, nil
	a.mu.Unlock()
	selected.close()
	if conn != nil && !connectionClosed(conn) {
		return conn.Close()
	}
	return nil
}

// Shutdown 先停止连接与重连，再尝试 detach 当前会话并关 socket。
// 如果有正在执行的会话变更，等其退出，但最多等到调用方的退出期限。
func (a *App) Shutdown(ctx context.Context) {
	a.mu.Lock()
	a.cancelLife()
	a.mu.Unlock()
	select {
	case a.gate <- struct{}{}:
		defer func() { <-a.gate }()
	case <-ctx.Done():
		_ = a.Close()
		return
	}
	defer a.Close()
	a.mu.RLock()
	conn, sessions := a.conn, a.sessions
	a.mu.RUnlock()
	if conn != nil && !connectionClosed(conn) && ctx.Err() == nil {
		// 即使 RPC 正阻塞于写 socket，退出期限也能强制关闭连接。
		stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
		defer stop()
		_ = sessions.Detach(ctx)
	}
}

// wireConnection 只允许已发布连接引起 App 状态更新；恢复中的连接可以暂存
// 配置推送，Store 与 Timeline 也仍消费本连接的通知，但不触发 UI。
func (a *App) wireConnection(conn *runtime.Conn, sessions *session.Store, tl *timeline.Timeline, onConfigState func(*protocol.ConfigParams)) {
	isCurrent := func() bool {
		a.mu.RLock()
		defer a.mu.RUnlock()
		return a.conn == conn && a.life.Err() == nil
	}
	notify := func() {
		if isCurrent() {
			a.notify()
		}
	}
	sessions.SetOnChange(notify)
	tl.SetOnChange(notify)
	conn.OnNotification(func(notification protocol.Notification) {
		if notification.Method == protocol.NotifyConfigState {
			if config, err := decodeConnectionConfig(notification.Params); err == nil {
				onConfigState(config)
			}
			return
		}
		if tl.HandleNotification(notification) {
			// 发布已收到的数据，不在 App 再加一层等待。视图复用未变的历史。
			tl.Flush()
			// 加载事件既是当前对话的过程，也应刷新设置页的技能状态。
			if notification.Method == protocol.NotifySkillLoad && isCurrent() {
				a.handleAppNotification(notification)
			}
			return
		}
		if !sessions.HandleNotification(notification) && isCurrent() {
			a.handleAppNotification(notification)
		}
	})
}
