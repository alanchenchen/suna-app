package app

import (
	"context"
	"fmt"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 本文件处理三类“状态推送”通知：config.state、memory.state、mcp.updated。
//
// 它们都是 Runtime 主动推送的权威状态，客户端必须据此重建本地快照，
// 而不是等用户下次打开设置页才刷新。忽略它们会导致设置页显示过期数据。

// HandleConfigState 处理 config.state：配置变更后的全局推送。
func (a *App) HandleConfigState(params protocol.ConfigParams) {
	a.mu.Lock()
	a.config = &params
	a.mu.Unlock()
	a.notify()
}

// HandleMemoryState 处理 memory.state：记忆变更后的推送。
func (a *App) HandleMemoryState(params protocol.MemoryListResult) {
	a.mu.Lock()
	a.memories = params.Memories
	a.mu.Unlock()
	a.notify()
}

// HandleMCPUpdated 处理 mcp.updated：单个 MCP server 的状态增量。
//
// 按 server.id 覆盖本地快照，不重建整个列表：其他 server 的状态不变。
func (a *App) HandleMCPUpdated(params protocol.MCPUpdatedParams) {
	a.mu.Lock()
	replaced := false
	for i := range a.mcpServers {
		if a.mcpServers[i].ID == params.Server.ID {
			a.mcpServers[i] = params.Server
			replaced = true
			break
		}
	}
	if !replaced {
		a.mcpServers = append(a.mcpServers, params.Server)
	}
	a.mu.Unlock()
	a.notify()
}

// ClearMemory 清空全部记忆。
func (a *App) ClearMemory(ctx context.Context) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	if _, err := conn.Call(ctx, protocol.MethodMemoryClear, nil); err != nil {
		return err
	}
	return a.LoadMemory(ctx)
}

// DaemonStatus 查询 Runtime 状态。
//
// 用于诊断展示：版本、连接数、当前模型等。
func (a *App) DaemonStatus(ctx context.Context) (*protocol.DaemonStatusResult, error) {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return nil, fmt.Errorf("runtime is not connected")
	}
	var result protocol.DaemonStatusResult
	if err := conn.CallInto(ctx, protocol.MethodDaemonStatus, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
