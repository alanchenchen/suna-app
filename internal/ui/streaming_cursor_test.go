package ui

import (
	"github.com/egoist/mygo/ui"
)

// streamingCursorAt 返回当前帧流式正文实际带的光标，闪烁相位决定有无。
//
// 用于断言正文内容而不依赖闪烁时机：光标是装饰，不该让测试随相位抖动。
func streamingCursorAt(tester *ui.Tester) string {
	for _, text := range tester.Texts() {
		if len(text) > 0 && text[len(text)-len(streamingCursor):] == streamingCursor {
			return streamingCursor
		}
	}
	return ""
}
