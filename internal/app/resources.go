package app

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Memory 返回最近一次读取的记忆列表。
func (a *App) Memory() []protocol.MemoryItem {
	a.mu.RLock()
	memories := a.memories
	a.mu.RUnlock()
	return memories
}

// LoadMemory 读取记忆列表。
func (a *App) LoadMemory(ctx context.Context) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	var result protocol.MemoryListResult
	if err := conn.CallInto(ctx, protocol.MethodMemoryList, nil, &result); err != nil {
		return err
	}
	a.mu.Lock()
	a.memories = result.Memories
	a.mu.Unlock()
	a.notify()
	return nil
}

// DeleteMemory 删除一条记忆。
func (a *App) DeleteMemory(ctx context.Context, id string) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	params := protocol.MemoryDeleteParams{ID: id}
	if _, err := conn.Call(ctx, protocol.MethodMemoryDelete, params); err != nil {
		return err
	}
	return a.LoadMemory(ctx)
}

// Skills 返回最近一次读取的 Skill 列表。
func (a *App) Skills() []protocol.SkillInfo {
	a.mu.RLock()
	skills := a.skills
	a.mu.RUnlock()
	return skills
}

// LoadSkills 读取 Skill 列表。
func (a *App) LoadSkills(ctx context.Context) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	var result protocol.SkillListResult
	if err := conn.CallInto(ctx, protocol.MethodSkillList, nil, &result); err != nil {
		return err
	}
	a.mu.Lock()
	a.skills = result.Skills
	a.mu.Unlock()
	a.notify()
	return nil
}

// SetSkillEnabled 启用或禁用一个 Skill。
func (a *App) SetSkillEnabled(ctx context.Context, name, scope string, enabled bool) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	params := protocol.SkillSetParams{Name: name, Scope: scope, Enabled: enabled}
	if _, err := conn.Call(ctx, protocol.MethodSkillSet, params); err != nil {
		return err
	}
	return a.LoadSkills(ctx)
}

// MCPServers 返回最近一次读取的 MCP server 列表。
func (a *App) MCPServers() []protocol.MCPServerInfo {
	a.mu.RLock()
	servers := slices.Clone(a.mcpServers)
	a.mu.RUnlock()
	return servers
}

// LoadMCP 读取 MCP server 列表。
func (a *App) LoadMCP(ctx context.Context) error {
	a.mu.RLock()
	conn := a.conn
	a.mu.RUnlock()
	if conn == nil {
		return fmt.Errorf("runtime is not connected")
	}
	var result protocol.MCPListResult
	if err := conn.CallInto(ctx, protocol.MethodMCPList, nil, &result); err != nil {
		return err
	}
	a.mu.Lock()
	a.mcpServers = result.Servers
	a.mu.Unlock()
	a.notify()
	return nil
}

// ToggleMCP 启用或禁用一个 MCP server。
func (a *App) ToggleMCP(ctx context.Context, name string, active bool) error {
	a.mu.RLock()
	conn, hello, status := a.conn, a.hello, a.status
	a.mu.RUnlock()
	if conn == nil || connectionClosed(conn) || status != StatusReady {
		return fmt.Errorf("runtime is not connected")
	}
	if hello == nil || !hello.Catalog.HasMethod(protocol.MethodMCPToggle) {
		return fmt.Errorf("runtime does not support mcp.toggle")
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("mcp server name is required")
	}
	params := protocol.MCPSetParams{Name: name, Active: active}
	_, err := conn.Call(ctx, protocol.MethodMCPToggle, params)
	// mcp.updated 是操作后的权威状态，不能把额外 list 失败当成操作失败。
	return err
}

// ReloadMCP 只重载指定 server；状态通过 mcp.updated 推送。
func (a *App) ReloadMCP(ctx context.Context, name string) error {
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("mcp server name is required")
	}
	a.mu.RLock()
	conn, hello, status := a.conn, a.hello, a.status
	a.mu.RUnlock()
	if conn == nil || connectionClosed(conn) || status != StatusReady {
		return fmt.Errorf("runtime is not connected")
	}
	if hello == nil || !hello.Catalog.HasMethod(protocol.MethodMCPReload) {
		return fmt.Errorf("runtime does not support mcp.reload")
	}
	_, err := conn.Call(ctx, protocol.MethodMCPReload, struct {
		Name string `json:"name"`
	}{Name: name})
	return err
}
