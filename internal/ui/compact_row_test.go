package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// 压缩终态行：手动压缩的未采用/失败/取消不能什么都不显示，
// 否则用户只看到菜单重新可点，分不清是压缩完了还是失败。
func TestCompactRowLabels(t *testing.T) {
	msg := locales.In("en")
	tests := []struct {
		name  string
		state *protocol.CompactState
		want  string
	}{
		{"nil", nil, ""},
		{"preparing", &protocol.CompactState{State: "preparing"}, ""},
		{"ready", &protocol.CompactState{State: "ready"}, ""},
		{"no source", &protocol.CompactState{State: "skipped", Reason: "no_source"}, msg.CompactNoSource()},
		{"no gain", &protocol.CompactState{State: "skipped", Reason: "no_gain"}, msg.CompactUnchanged()},
		{"failed", &protocol.CompactState{State: "failed"}, msg.CompactFailed()},
		{"cancelled", &protocol.CompactState{State: "cancelled"}, msg.CompactCancelled()},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := compactRowLabel(msg, tt.state); got != tt.want {
				t.Fatalf("compactRowLabel() = %q, want %q", got, tt.want)
			}
		})
	}

	applied := &protocol.CompactState{
		State: "applied", Kind: protocol.CompactKindTools, Wait: "manual",
		Result: &protocol.CompactResult{BeforeTokens: 10000, AfterTokens: 6000},
	}
	if got := compactRowLabel(msg, applied); got == "" {
		t.Fatal("applied row lost its label")
	}
}

// 退回的运行中消息回到草稿：退回内容在前，用户重新打的字保留在后。
func TestRestoreReturnedDraft(t *testing.T) {
	c := NewComposer()
	c.draft = "重新打的"
	c.restoreReturned([]string{"被退回的", " "})
	if c.draft != "被退回的\n重新打的" {
		t.Fatalf("draft = %q", c.draft)
	}
	if !c.focus {
		t.Fatal("restored draft must take focus")
	}

	empty := NewComposer()
	empty.focus = false
	empty.restoreReturned(nil)
	if empty.focus {
		t.Fatal("empty restore must not steal focus")
	}
}
