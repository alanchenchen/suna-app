package app

import (
	"context"
	"time"

	"github.com/alanchenchen/suna-app/internal/runtime"
)

const (
	reconnectAttempts  = 5
	reconnectBaseDelay = 500 * time.Millisecond
	reconnectMaxDelay  = 8 * time.Second
	// 每次重连独立限时，覆盖启动、握手和恢复快照。
	reconnectAttemptTimeout = 30 * time.Second
)

func reconnectDelay(attempt int) time.Duration {
	return min(reconnectBaseDelay<<attempt, reconnectMaxDelay)
}

// watchConnection 只监听传入的 socket，不通过 App 字段重新选取连接。
// 手动重试或 App 关闭会取消此 goroutine；Connect 调用方的 context 不会。
func (a *App) watchConnection(ctx context.Context, conn *runtime.Conn) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-conn.Closed():
		}
		conn = a.reconnect(ctx, conn)
		if conn == nil {
			return
		}
	}
}

// reconnect 重新执行发现和 serve，而不是复用可能随 daemon idle-exit 失效的地址。
// 退避期间不持有 gate，允许手动重试接管；持锁后再检查 watcher 是否过期。
func (a *App) reconnect(ctx context.Context, disconnected *runtime.Conn) *runtime.Conn {
	_, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	if a.life.Err() != nil || a.conn != disconnected {
		a.mu.Unlock()
		unlock()
		return nil
	}
	a.conn, a.hello, a.control = nil, nil, nil
	a.status = StatusDisconnected
	a.failure = &Failure{Status: StatusDisconnected, Message: "连接已断开，正在重连…", Retryable: true}
	a.mu.Unlock()
	a.notify()
	unlock()

	for attempt := range reconnectAttempts {
		timer := time.NewTimer(reconnectDelay(attempt))
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}

		attemptCtx, cancel := context.WithTimeout(ctx, reconnectAttemptTimeout)
		operationCtx, release, lockErr := a.lockOperation(attemptCtx)
		if lockErr != nil {
			cancel()
			return nil
		}
		conn, err := a.connectOnce(operationCtx)
		if err != nil && ctx.Err() == nil && attempt == reconnectAttempts-1 {
			a.failFrom(err)
		}
		release()
		cancel()
		if err == nil {
			return conn
		}
	}
	return nil
}
