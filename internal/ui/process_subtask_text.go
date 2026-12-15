package ui

import (
	"strings"
	"unicode/utf8"
)

// subtaskTaskText 取 spawn 的 task 原文，供展开时看全文。
//
// 只做 UTF-8 校验：坏字节会让渲染出问题。不截断、不过滤内容，
// 展开就是要看模型实际收到了什么。
func subtaskTaskText(value any) string {
	text, ok := value.(string)
	if !ok || len(text) > 64*1024 || !utf8.ValidString(text) {
		return ""
	}
	return strings.ReplaceAll(text, "\r\n", "\n")
}

// subtaskSummary 把完整任务压成主行用的一句摘要：第一行、折叠空白。
func subtaskSummary(task string) string {
	for line := range strings.SplitSeq(task, "\n") {
		if line = strings.Join(strings.Fields(line), " "); line != "" {
			return line
		}
	}
	return ""
}
