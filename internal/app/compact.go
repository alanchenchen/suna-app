package app

import (
	"context"
	"errors"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Compact 请求 Runtime 压缩调用时选中的会话，返回准入的 compact_id。
// 此请求不等待结果；applied 通知也不是可用于替换时间线的事件栅栏。
func (a *App) Compact(ctx context.Context) (string, error) {
	a.mu.RLock()
	conn, sessions, hello := a.conn, a.sessions, a.hello
	a.mu.RUnlock()
	if conn == nil || connectionClosed(conn) {
		return "", errNotConnected
	}
	selectedID := sessions.CurrentID()
	if selectedID == "" {
		return "", errors.New("no session is attached")
	}

	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return "", err
	}
	defer unlock()
	current, _, err := a.chatState()
	if err != nil {
		return "", err
	}
	// 请求没有 session_id 参数。等待 gate 期间若切换到别的会话或重连，
	// 不得把压缩请求发送给新的 attachment。
	if current != sessions || current.CurrentID() != selectedID {
		return "", errors.New("session attachment changed before compaction")
	}
	if !hello.Catalog.HasMethod(protocol.MethodSessionCompact) || !hello.Catalog.HasNotification(protocol.NotifySessionCompactState) {
		return "", errors.New("runtime does not support session compaction")
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}
	// 是否空闲由 Runtime 准入检查；本地状态无法限制其他客户端启动 run。
	id, err := sessions.Compact(ctx)
	if err == nil && id == "" {
		return "", errors.New("runtime did not return a compact ID")
	}
	return id, err
}
