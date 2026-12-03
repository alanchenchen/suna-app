package ui

import (
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// deriveSessionTitle 从用户首条消息推导会话标题。
//
// 逻辑与 TUI 的 deriveSessionTitle 一致（internal/tui/sessions.go:123）：
// 取首行、去掉常见礼貌前缀、截断到 28 字。Runtime 不生成 title，
// 标题由客户端从首条消息截取，因此 App 必须自己做，否则侧栏只能显示 cwd。
func deriveSessionTitle(input string) string {
	line := strings.TrimSpace(strings.Split(strings.ReplaceAll(input, "\r\n", "\n"), "\n")[0])
	for _, prefix := range []string{"请帮我", "帮我", "请", "我想", locales.ActionResume()} {
		line = strings.TrimSpace(strings.TrimPrefix(line, prefix))
	}
	line = strings.Trim(line, " ，。,.!！?？")
	if line == "" {
		return ""
	}
	runes := []rune(line)
	if len(runes) > 28 {
		line = string(runes[:28]) + "…"
	}
	return line
}

// shouldAutoTitle 报告是否应该为会话自动生成标题。
//
// 与 TUI 一致：标题为空或等于 cwd 的 basename 时才覆盖，
// 避免覆盖用户手动改过的标题。
func shouldAutoTitle(info protocol.SessionInfo) bool {
	title := strings.TrimSpace(info.Title)
	return title == "" || title == defaultSessionTitle(info.CWD)
}

// defaultSessionTitle 返回 cwd 的默认标题。
func defaultSessionTitle(cwd string) string {
	base := strings.TrimSpace(filepath.Base(cwd))
	if base == "" || base == "." || base == string(filepath.Separator) {
		return "session"
	}
	return base
}

// sessionLabel 返回侧栏里会话的展示名。
//
// 优先标题；没有标题时退回 cwd 的 basename，最后退回会话 ID 前缀。
func sessionLabel(info protocol.SessionInfo) string {
	if title := strings.TrimSpace(info.Title); title != "" {
		return title
	}
	if cwd := strings.TrimSpace(info.CWD); cwd != "" {
		return defaultSessionTitle(cwd)
	}
	if len(info.ID) > 8 {
		return info.ID[:8]
	}
	return info.ID
}
