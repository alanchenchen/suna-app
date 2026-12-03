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
		{1000, "1.0k"},
		{12400, "12k"},
		{200000, "200k"},
		{1000000, "1.0M"},
	}
	for _, tt := range tests {
		if got := formatTokens(tt.in); got != tt.want {
			t.Fatalf("formatTokens(%d) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestCacheHitLabelUsesLatestInputAndReportedCache(t *testing.T) {
	msg := locales.In("zh-Hans")
	for _, tc := range []struct {
		usage timeline.Usage
		want  string
	}{
		{timeline.Usage{InputTokens: 16000, CacheReadTokens: 12400, CacheReadKnown: true}, "78% · 12.4k"},
		{timeline.Usage{InputTokens: 16000}, "—"},
		{timeline.Usage{InputTokens: 16000, CacheReadKnown: true}, "0% · 0"},
		{timeline.Usage{InputTokens: 16000, CacheReadTokens: 16000, CacheReadKnown: true}, "100% · 16k"},
		{timeline.Usage{InputTokens: 0, CacheReadKnown: true}, "—"},
	} {
		if got := cacheHitLabel(msg, tc.usage); got != tc.want {
			t.Errorf("cacheHitLabel(%+v) = %q, want %q", tc.usage, got, tc.want)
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
	if short != msg.CompactBackground() || detail != msg.CompactBackgroundScope(msg.CompactScopeTools()) || compactWaitStatus(msg, bg) != "" {
		t.Fatal("background status misplaced")
	}
	bg.State = "ready"
	if short, detail = compactContextStatus(msg, bg); short != "" || detail != msg.CompactReady() {
		t.Fatal("ready must not claim applied")
	}
	bg.Wait = "hard_limit"
	if compactWaitStatus(msg, bg) == "" {
		t.Fatal("blocking ready hidden")
	}
	bg.Wait = "future"
	if compactWaitStatus(msg, bg) != "" {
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
