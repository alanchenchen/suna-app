package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

// token 数必须格式化成紧凑形式，避免状态栏被长数字撑开。
func TestFormatTokens(t *testing.T) {
	tests := []struct {
		in   int
		want string
	}{
		{0, "0"},
		{-1, "0"},
		{999, "999"},
		{1000, "1k"},
		{12400, "12k"},
		{200000, "200k"},
		{1000000, "1M"},
	}
	for _, tt := range tests {
		if got := formatTokens(tt.in); got != tt.want {
			t.Fatalf("formatTokens(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// cachePercentLabel 的边界必须区分“几乎全命中”与“完全命中”。
func TestCachePercentLabelBoundaries(t *testing.T) {
	for _, tc := range []struct {
		percent  float64
		read, in int
		want     string
	}{
		{78, 12400, 16000, "78%"},
		{0.4, 64, 16000, "<1%"},
		{99.6, 15930, 16000, ">99%"},
		{100, 16000, 16000, "100%"},
		{0, 0, 16000, "0%"},
	} {
		if got := cachePercentLabel(tc.percent, tc.read, tc.in); got != tc.want {
			t.Errorf("cachePercentLabel(%v,%d,%d) = %q, want %q", tc.percent, tc.read, tc.in, got, tc.want)
		}
	}
}

// 上下文百分比必须正确处理未知窗口，不能除零。
func TestUsageContextPercent(t *testing.T) {
	tests := []struct {
		name  string
		usage timeline.Usage
		want  int
	}{
		{name: "unknown window", usage: timeline.Usage{ContextTokens: 100}, want: 0},
		{name: "no tokens", usage: timeline.Usage{ContextWindow: 200000}, want: 0},
		{name: "half", usage: timeline.Usage{ContextTokens: 100000, ContextWindow: 200000}, want: 50},
		{name: "full", usage: timeline.Usage{ContextTokens: 200000, ContextWindow: 200000}, want: 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.usage.ContextPercent(); got != tt.want {
				t.Fatalf("ContextPercent() = %d, want %d", got, tt.want)
			}
		})
	}
}

// 压缩状态必须按语义翻译，未知状态不制造文案。
func TestCompactPresentation(t *testing.T) {
	msg := locales.In("en")
	bg := &protocol.CompactState{State: "preparing", Kind: protocol.CompactKindTools}
	short, detail := compactContextStatus(msg, bg)
	if short != msg.CompactBackground() || detail != msg.CompactBackgroundScope(msg.CompactScopeTools()) || waitLabel(msg, bg) != "" {
		t.Fatal("background status misplaced")
	}
	bg.State = "ready"
	if short, detail = compactContextStatus(msg, bg); short != "" || detail != msg.CompactReady() {
		t.Fatal("ready must not claim applied")
	}
	bg.Wait = "hard_limit"
	if waitLabel(msg, bg) == "" {
		t.Fatal("blocking ready hidden")
	}
	bg.Wait = "future"
	if waitLabel(msg, bg) != "" {
		t.Fatal("unknown wait treated as blocking")
	}
	bg.State = "failed"
	if short, detail = compactContextStatus(msg, bg); short != "" || detail != "" {
		t.Fatal("background failure visible")
	}
	state := &protocol.CompactState{State: "applied", Result: &protocol.CompactResult{BeforeTokens: 180000, AfterTokens: 130000}}
	if got := compactRowLabel(msg, state); got != msg.CompactAppliedScope(msg.CompactScopeGeneric())+" · "+msg.CompactFreed("50k") {
		t.Fatalf("row: %q", got)
	}
	state.Result = &protocol.CompactResult{}
	if got := compactRowLabel(msg, state); got != msg.CompactAppliedScope(msg.CompactScopeGeneric()) {
		t.Fatalf("invented statistics: %q", got)
	}
}
