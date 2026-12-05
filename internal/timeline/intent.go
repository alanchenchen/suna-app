package timeline

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// intentRunes 限制一步意图的展示长度。intent 由模型生成，长度不受协议约束；
// 时间线只保留可读的一段，不把整段自由文本塞进标题。
const intentRunes = 120

// guardReasonRunes 限制拒绝原因在行内的长度。
//
// Runtime 只公布 Reason 原文（如 `workspace boundary: exec.path "…" resolves to …`），
// 稳定枚举只存在它的 audit 表里，没进 wire；因此这里只能截断展示，不能映射成本地化短句。
const guardReasonRunes = 160

// safeIntent 规范化 Runtime 公布的意图文本。
//
// 只做展示级清洗：折叠空白、去掉控制字符、限制长度。不解析、不推断语义，
// 也不因为文本可疑就丢弃——它不是状态来源，只是标题上的说明。
func safeIntent(intent string) string {
	return sanitizeLine(intent, intentRunes)
}

// safeGuardReason 规范化拒绝原因：折叠空白、去控制字符、限长。
// 只做展示级清洗，不解析语义，也不从文本推断拒绝类型。
func safeGuardReason(reason string) string {
	return sanitizeLine(reason, guardReasonRunes)
}

// sanitizeLine 把自由文本压成一行可展示文本，超长时保留前 limit-1 个字符加省略号。
// 无效 UTF-8 直接丢弃：宁可没有说明，也不展示乱码。
func sanitizeLine(text string, limit int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	// 先校验再清洗：strings.Map 会把非法字节换成 U+FFFD，之后就查不出乱码了。
	if !utf8.ValidString(text) {
		return ""
	}
	// 控制字符（含换行、方向覆盖）会让单行标题排版错乱，统一压成空格。
	text = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || r == '\u202e' || r == '\u202d' {
			return -1
		}
		return r
	}, text)
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return ""
	}
	if utf8.RuneCountInString(text) <= limit {
		return text
	}
	runes := []rune(text)
	return strings.TrimSpace(string(runes[:limit-1])) + "…"
}
