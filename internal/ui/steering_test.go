package ui

import "testing"

// 文本截断必须按字符数，不能切坏多字节字符。
func TestTruncateText(t *testing.T) {
	if got := truncateText("短", 10); got != "短" {
		t.Fatalf("truncateText(短) = %q, want 短", got)
	}
	long := "这是一段很长的中文文本需要被截断"
	got := truncateText(long, 5)
	if runes := []rune(got); len(runes) != 6 {
		t.Fatalf("truncated length = %d runes, want 6 (5 + ellipsis)", len(runes))
	}
}
