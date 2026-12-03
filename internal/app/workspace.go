package app

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// SetWorkspace 只更新 Runtime 共享的 Guard 边界，不修改会话 cwd 或其它通用配置。
// directory 为空只用于显式关闭；expected 与 hello 是用户确认时看到的边界与连接。
func (a *App) SetWorkspace(ctx context.Context, hello *protocol.HelloResult, expected, directory string) error {
	// Runtime 会 TrimSpace。拒绝可能因此指向另一个目录的选择，且不能把
	// 无效选择转换成 ""（关闭边界）。目录存在性、符号链接及最终边界由 Runtime 决定。
	if directory != "" && (strings.TrimSpace(directory) != directory || !filepath.IsAbs(directory)) {
		return errors.New("choose an absolute folder path without leading or trailing whitespace")
	}
	a.mu.RLock()
	conn, before := a.conn, a.config
	switch {
	case conn == nil || connectionClosed(conn) || a.status != StatusReady:
		a.mu.RUnlock()
		return errNotConnected
	case a.hello == nil || !a.hello.Catalog.HasMethod(protocol.MethodConfigGet) || !a.hello.Catalog.HasMethod(protocol.MethodConfigSet):
		a.mu.RUnlock()
		return errors.New("runtime does not support workspace configuration")
	case a.hello != hello || before == nil || before.Workspace != expected:
		a.mu.RUnlock()
		return errors.New("the runtime or workspace boundary changed; review the current setting and try again")
	}
	a.mu.RUnlock()
	if err := ctx.Err(); err != nil {
		return err
	}

	// 非 nil 的空字符串才表示关闭；省略 workspace 表示保留原设置。
	// 协议没有 compare-and-set；上面的检查只能挡住已知的并发变更，不能锁住其它客户端。
	raw, err := conn.Call(ctx, protocol.MethodConfigSet, protocol.ConfigSetParams{
		Action: protocol.ConfigActionUpdateGeneral, Workspace: &directory,
	})
	if err != nil {
		return err
	}
	config, err := decodeConnectionConfig(raw)
	if err != nil {
		return fmt.Errorf("invalid workspace configuration response: %w", err)
	}
	// 设定目录后 Runtime 可能返回解析过符号链接的实路径，不比较字符串拼写。
	if (directory == "" && config.Workspace != "") || (directory != "" && !filepath.IsAbs(config.Workspace)) {
		return errors.New("runtime did not confirm the requested workspace boundary")
	}
	a.cacheConfig(conn, before, config)
	return nil
}
