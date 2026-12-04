package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// waitLabel 只取文案部分，忽略是否需要继续刷新。
func waitLabel(msg locales.Messages, state *protocol.CompactState) string {
	label, _ := compactWaitLabel(msg, state, time.Time{}, time.Time{})
	return label
}

// 压缩等待显示已用时长，且每秒请求刷新；没有时长时退回原提示。
func TestCompactWaitShowsElapsed(t *testing.T) {
	msg := locales.In("en")
	state := &protocol.CompactState{State: "preparing", Wait: "manual", PrepareElapsedMs: 2000}
	received := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)

	label, ticking := compactWaitLabel(msg, state, received, received.Add(3500*time.Millisecond))
	if label != msg.CompactWaitElapsed(msg.CompactManualWait(), "5.5s") {
		t.Fatalf("elapsed label = %q", label)
	}
	if !ticking {
		t.Fatal("elapsed label must keep ticking")
	}

	// 没有上报也没有收到时刻：不能编造 0.0s。
	if label, ticking := compactWaitLabel(msg, &protocol.CompactState{State: "preparing", Wait: "manual"}, time.Time{}, time.Time{}); label != msg.CompactManualWait() || ticking {
		t.Fatalf("missing elapsed = %q ticking=%v", label, ticking)
	}

	// 非阻塞状态不显示等待。
	if label, _ := compactWaitLabel(msg, &protocol.CompactState{State: "applied"}, received, received); label != "" {
		t.Fatalf("applied state showed a wait label: %q", label)
	}
}
