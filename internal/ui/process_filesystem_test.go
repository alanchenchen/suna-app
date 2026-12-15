package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 删除文件、删除空目录、递归删除目录是不同量级的操作，不能都叫「删除路径」。
func TestFilesystemOperationDistinguishesKind(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct {
		name   string
		action string
		kind   string
		recur  bool
		want   string
	}{
		{"remove file", "remove", "file", false, msg.ProcessRemoveFile()},
		{"remove empty dir", "remove", "dir", false, msg.ProcessRemoveFolder()},
		{"remove recursive dir", "remove", "dir", true, msg.ProcessRemoveFolderRecursive()},
		{"remove missing", "remove", "missing", false, msg.ProcessRemoveMissing()},
		{"copy file", "copy", "file", false, msg.ProcessCopyFile()},
		{"copy recursive dir", "copy", "dir", true, msg.ProcessCopyFolderRecursive()},
		{"move file", "move", "file", false, msg.ProcessMoveFile()},
		{"move dir", "move", "dir", false, msg.ProcessMoveFolder()},
		// 没有 entry_kind 时不能猜，退回原本文案。
		{"remove unknown", "remove", "", false, msg.ProcessRemovePath()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := &timeline.Entry{
				Tool:       "filesystem",
				ToolParams: map[string]any{"action": tc.action, "path": "/tmp/x"},
				ToolFeedback: timeline.ToolFeedback{
					Action: tc.action, EntryKind: tc.kind, Recursive: tc.recur,
				},
			}
			if got := toolOperation("en", entry); got != tc.want {
				t.Fatalf("toolOperation = %q, want %q", got, tc.want)
			}
		})
	}
}

// HTTP 状态码和响应大小是结果本身，必须出现在主行。
func TestToolHeadingShowsHTTPResult(t *testing.T) {
	msg := locales.In("en")
	entry := &timeline.Entry{
		Tool: "http", ToolStatus: timeline.ToolDone,
		ToolParams:   map[string]any{"method": "GET", "url": "https://api.example.com"},
		ToolFeedback: timeline.ToolFeedback{HTTPStatus: 404, BodyBytes: ptrInt64(12 * 1024)},
	}
	title := toolHeading(nil, entry).title
	want := msg.ProcessNetwork() + " · GET · 404 · 12.0KB"
	if title != want {
		t.Fatalf("http heading = %q, want %q", title, want)
	}
}

// 搜索匹配数放主行，展开不再重复。
func TestToolHeadingShowsSearchCount(t *testing.T) {
	msg := locales.In("en")
	entry := &timeline.Entry{
		Tool: "search", ToolStatus: timeline.ToolDone,
		ToolParams:   map[string]any{"path": "/home/docs", "pattern": "x"},
		ToolFeedback: timeline.ToolFeedback{MatchedFiles: ptrInt64(12)},
	}
	title := toolHeading(nil, entry).title
	if want := msg.ProcessSearch() + ` · "x" · ` + msg.ProcessSearchMatchedFiles("12"); title != want {
		t.Fatalf("search heading = %q, want %q", title, want)
	}
	// 搜索词在主行，匹配数也不在展开里重复。
	if fields := toolDetailFields(msg, entry); len(fields) != 2 {
		t.Fatalf("search details = %+v", fields)
	}
}

func ptrInt64(v int64) *int64 { return &v }

// 分组展开本身就是「要看细节」：组内 exec 的完整命令直接显示，
// 不再要求用户对子行再点一次。
func TestGroupedExecShowsCommandInline(t *testing.T) {
	entries := []*timeline.Entry{
		{ID: "c1", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
			ToolParams: map[string]any{"command": "npm run build"}},
		{ID: "c2", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
			ToolParams: map[string]any{"command": "npm test"}},
	}
	rows := BuildRows(entries)
	if len(rows) != 1 || len(rows[0].Tools) != 2 {
		t.Fatalf("commands did not group: %+v", rows)
	}
	view := &TimelineView{expanded: map[string]bool{rows[0].Tools[0].ID: true}}
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(16).Children(func() { view.toolRow(c, LightTheme(), rows[0]) })
	}, 600, 400)
	tester.SetLocale("en")
	tester.Frame()

	// 展开分组后，两条命令都应直接可见，且子行没有 disclosure。
	for _, want := range []string{"npm run build", "npm test"} {
		if !tester.HasText(want) {
			t.Fatalf("grouped command %q not shown: %v", want, tester.Texts())
		}
	}
	disclosures := 0
	for _, a := range tester.AccessAll() {
		if a.Role == ui.RoleDisclosure {
			disclosures++
		}
	}
	if disclosures != 1 {
		t.Fatalf("nested disclosures = %d, want only the group header", disclosures)
	}
}

// 已知的 0 不展示：`+0 −3` 不如 `−3` 清楚；两边都是 0 时标题已经说明操作。
func TestFileDeltaTagsSkipZero(t *testing.T) {
	for _, tc := range []struct {
		name     string
		added    *int64
		removed  *int64
		wantTags []string
	}{
		{"both positive", ptrInt64(3), ptrInt64(2), []string{"+3", "−2"}},
		{"only added", ptrInt64(3), ptrInt64(0), []string{"+3"}},
		{"only removed", ptrInt64(0), ptrInt64(4), []string{"−4"}},
		{"both zero", ptrInt64(0), ptrInt64(0), nil},
		// nil 是未知，同样不补零值。
		{"unknown", nil, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := &timeline.Entry{Tool: "editfile", ToolFeedback: timeline.ToolFeedback{
				AddedLines: tc.added, RemovedLines: tc.removed,
			}}
			got := fileDeltaTags(entry)
			if len(got) != len(tc.wantTags) {
				t.Fatalf("fileDeltaTags = %v, want %v", got, tc.wantTags)
			}
			for i := range got {
				if got[i] != tc.wantTags[i] {
					t.Fatalf("fileDeltaTags = %v, want %v", got, tc.wantTags)
				}
			}
		})
	}
}
