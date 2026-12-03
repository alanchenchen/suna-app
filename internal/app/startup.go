package app

import (
	"context"
	"time"
)

const (
	startupConnectTimeout = 30 * time.Second
	startupUpdateTimeout  = 45 * time.Second
)

// Starting 表示启动连接和会话恢复尚未完成。
func (a *App) Starting() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.starting
}

// Start 连接并恢复最近会话。只有 App 更新后的这次重启才尝试配套升级；
// 普通启动和重连不检查或自动下载运行组件。
func (a *App) Start(ctx context.Context, afterAppUpdate bool) {
	a.mu.Lock()
	a.starting = true
	a.mu.Unlock()
	a.notify()
	defer func() {
		a.mu.Lock()
		a.starting = false
		a.mu.Unlock()
		a.notify()
	}()

	connectCtx, cancel := context.WithTimeout(ctx, startupConnectTimeout)
	err := a.Connect(connectCtx)
	cancel()
	if err != nil { // 不兼容时保留阻塞页，不尝试未经握手验证的自动更新。
		return
	}

	if afterAppUpdate && ctx.Err() == nil {
		a.mu.RLock()
		canTry := a.life.Err() == nil && updateCandidate(a.status, a.conn, a.hello, a.selection, a.pairedRuntimeTag)
		a.mu.RUnlock()
		if canTry {
			updateCtx, cancel := context.WithTimeout(ctx, startupUpdateTimeout)
			_ = a.updateRuntime(updateCtx, true) // 兼容旧版仍可用时继续打开对话。
			cancel()
		}
	}
	if a.Status() == StatusReady {
		restoreCtx, cancel := context.WithTimeout(ctx, startupConnectTimeout)
		defer cancel()
		_ = a.Restore(restoreCtx)
	}
}
