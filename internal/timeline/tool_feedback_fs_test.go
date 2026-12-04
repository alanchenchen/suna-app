package timeline

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// fs_change 的 entry_kind / recursive / overwritten 必须被投影，否则界面无法区分。
func TestToolFeedbackProjectsFilesystemKind(t *testing.T) {
	params := protocol.ToolEndParams{
		Tool: "filesystem",
		Metadata: map[string]any{
			"kind": "fs_change", "action": "remove", "path": "/tmp/x",
			"entry_kind": "dir", "recursive": true, "overwritten": false,
			"entries": float64(12), "size": float64(4096),
		},
	}
	got := projectToolFeedback(params)
	if got.EntryKind != "dir" || !got.Recursive || got.Overwritten {
		t.Fatalf("fs_change projection = %+v", got)
	}
	if got.Entries == nil || *got.Entries != 12 {
		t.Fatalf("entries = %v", got.Entries)
	}

	// 失败结果没有 metadata，不能编造类型。
	failed := projectToolFeedback(protocol.ToolEndParams{Tool: "filesystem", Error: true})
	if failed.EntryKind != "" || failed.Recursive {
		t.Fatalf("failed result invented a kind: %+v", failed)
	}

	// 未知 entry_kind 不采用。
	odd := projectToolFeedback(protocol.ToolEndParams{
		Tool:     "filesystem",
		Metadata: map[string]any{"kind": "fs_change", "action": "remove", "entry_kind": "symlink"},
	})
	if odd.EntryKind != "" {
		t.Fatalf("unknown entry_kind accepted: %q", odd.EntryKind)
	}
}
