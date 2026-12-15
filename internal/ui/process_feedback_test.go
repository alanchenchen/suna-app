package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestProcessUsesRuntimeExecActions(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct {
		name   string
		params map[string]any
		want   string
	}{
		{"default", map[string]any{"command": "private command"}, msg.ProcessRunCommand()},
		{"run", map[string]any{"action": "run"}, msg.ProcessRunCommand()},
		{"background run", map[string]any{"action": "run", "background": true}, msg.ProcessBackgroundCommand()},
		{"background without action", map[string]any{"background": true}, msg.ProcessBackgroundCommand()},
		{"status", map[string]any{"action": "status"}, msg.ProcessCheckJob()},
		{"stop", map[string]any{"action": "stop"}, msg.ProcessStopJob()},
		{"not an action", map[string]any{"action": "background", "background": true}, msg.ProcessCommands()},
		{"bad enum type", map[string]any{"action": []any{"status"}}, msg.ProcessCommands()},
		{"bad background type", map[string]any{"background": "true"}, msg.ProcessRunCommand()},
		{"missing params", nil, msg.ProcessCommands()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			entry := &timeline.Entry{Tool: "exec", ToolParams: tc.params}
			if got := toolOperation("en", entry); got != tc.want {
				t.Fatalf("exec action label = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestProcessFeedbackUsesOnlyAllowlistedWireFields(t *testing.T) {
	msg := locales.In("en")
	const job = "00000000-0000-4000-8000-000000000001"
	for _, tc := range []struct {
		name, start, end, label string
		heading, details        []string
	}{
		{"background job", `{"id":"tool","tool":"exec","params":{"background":true,"command":"private data","env":{"EXAMPLE":"private data"}}}`,
			`{"id":"tool","tool":"exec","result":"private data","metadata":{"kind":"exec","action":"run","job_id":"` + job + `","log":"private data"}}`, msg.ProcessBackgroundCommand(), nil, []string{"Job: " + job}},
		{"exec end only", "", `{"id":"tool","tool":"exec","result":"private data","metadata":{"kind":"exec","action":"status","job_id":"` + job + `"}}`, msg.ProcessCheckJob(), nil, []string{"Job: " + job}},
		{"unstructured job", `{"id":"tool","tool":"exec","params":{"background":true}}`,
			`{"id":"tool","tool":"exec","result":"Exec started background job ` + job + `. private data","metadata":{"kind":"exec","action":"run","job_id":"private data"}}`, msg.ProcessBackgroundCommand(), nil, nil},
		{"search counts", `{"id":"tool","tool":"search","params":{"path":"/home/docs","pattern":"needle","limit":30}}`,
			`{"id":"tool","tool":"search","result":"Found 28 matches in 99 files. private data","metadata":{"kind":"search_result","files_matched":3,"matches":28,"truncated":true}}`,
			msg.ProcessSearch(), []string{`"needle"`, msg.ProcessSearchMatchedFiles("3")}, nil},
		{"zero count", `{"id":"tool","tool":"search","params":{"path":"."}}`, `{"id":"tool","tool":"search","metadata":{"kind":"search_result","files_matched":0}}`, msg.ProcessSearch(), []string{msg.ProcessSearchMatchedFiles("0")}, nil},
		{"bad count", `{"id":"tool","tool":"search"}`, `{"id":"tool","tool":"search","result":"Found 28 matches in 12 files. private data","metadata":{"kind":"search_result","files_matched":2.5}}`, msg.ProcessSearch(), nil, nil},
		{"list folder", `{"id":"tool","tool":"listdir","params":{"path":"/home/docs","limit":30}}`,
			`{"id":"tool","tool":"listdir","result":"Found 28 files. private data","result_bytes":90,"metadata":{"kind":"search_result","files_matched":28}}`, msg.ProcessListFolder(), []string{"docs"}, nil},
		{"copy entries", `{"id":"tool","tool":"filesystem","params":{"action":"copy","path":"/home/photos","destination":"C:\\workspace\\archive","recursive":true}}`,
			`{"id":"tool","tool":"filesystem","result":"private data","metadata":{"kind":"fs_change","action":"copy","entries":5,"destination":"private data"}}`, msg.ProcessCopyPath(), []string{"photos → archive"}, []string{"Source", "/home/photos", "Destination", "C:\\workspace\\archive", "Flags", "recursive · 5 items"}},
		{"read with truncated output has no empty disclosure", `{"id":"tool","tool":"readfile","params":{"path":"/home/notes.txt"}}`,
			`{"id":"tool","tool":"readfile","result":"private data","result_truncated":true}`, msg.ProcessReadFile(), []string{"notes.txt"}, nil},
		{"file edit keeps only useful metadata", `{"id":"tool","tool":"editfile","params":{"path":"/home/notes.txt","edits":[{"old_string":"private data","new_string":"private data"}]}}`,
			`{"id":"tool","tool":"editfile","result":"private data","result_truncated":true,"metadata":{"kind":"file_change","operation":"updated","replacements":2,"added_lines":3,"removed_lines":4}}`, msg.ProcessEditFile(), []string{"notes.txt", "+3", "−4"}, nil},
		{"partial file delta", `{"id":"tool","tool":"writefile","params":{"path":"notes.txt","content":"private data"}}`,
			`{"id":"tool","tool":"writefile","metadata":{"kind":"file_change","added_lines":0,"removed_lines":-1}}`, msg.ProcessWriteFile(), []string{"notes.txt"}, nil},
		{"failed edit", `{"id":"tool","tool":"editfile","params":{"path":"notes.txt"}}`,
			`{"id":"tool","tool":"editfile","error":true,"metadata":{"kind":"file_change","added_lines":1}}`, msg.ProcessEditFile(), []string{"notes.txt"}, nil},
		{"write creates file", `{"id":"tool","tool":"writefile","params":{"path":"/home/notes.txt","content":"private data","mode":"append"}}`,
			`{"id":"tool","tool":"writefile","metadata":{"kind":"file_change","operation":"created"}}`, msg.ProcessCreateFile(), []string{"notes.txt"}, nil},
		{"http method only", `{"id":"tool","tool":"http","params":{"method":"post","url":"https://api.example.com","headers":{"X-Example":"private data"},"body":"private data"}}`,
			`{"id":"tool","tool":"http","result":"private data"}`, msg.ProcessNetwork() + " · POST", nil, nil},
		{"image attachment", `{"id":"tool","tool":"read_image","params":{"source":"attachment:private data"}}`, `{"id":"tool","tool":"read_image"}`, msg.ProcessReadImage(), nil, nil},
		{"local image", `{"id":"tool","tool":"read_image","params":{"source":"/home/photo.jpg"}}`, `{"id":"tool","tool":"read_image"}`, msg.ProcessReadImage(), []string{"photo.jpg"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tl := timeline.New()
			if tc.start != "" {
				tl.HandleNotification(protocol.Notification{Method: "agent.tool_start", Params: []byte(tc.start)})
			}
			tl.HandleNotification(protocol.Notification{Method: "agent.tool_end", Params: []byte(tc.end)})
			row := BuildRows(tl.Entries())[0]
			v := NewTimelineView()
			tt := ui.NewTester(func(c *ui.Context) { v.toolRow(c, LightTheme(), row) }, 550, 350)
			title := tc.label
			tags := []string(nil)
			if len(tc.heading) > 0 {
				title += " · " + tc.heading[0]
				tags = tc.heading[1:]
			}
			state := processStatus(msg, row.Tools[0].ToolStatus)
			// 主行把结果摘要拼进 title，所以按前缀比对。
			if !tt.HasText(title) {
				t.Errorf("missing heading %q in %q", title, tt.Texts())
			}
			for _, tag := range tags {
				if !tt.HasText(tag) {
					t.Errorf("missing inline tag %q in %q", tag, tt.Texts())
				}
			}
			if len(tc.details) > 0 {
				if err := tt.Click(title); err != nil {
					t.Fatal(err)
				}
			}
			texts := tt.Texts()
			for _, want := range tc.details {
				if !tt.HasText(want) {
					t.Errorf("missing detail %q in %q", want, texts)
				}
			}
			for _, text := range texts {
				if !slices.Contains(tc.details, text) && !slices.Contains(tags, text) &&
					!slices.Contains(detailLabels(msg), text) &&
					!strings.HasPrefix(text, title) && text != title && text != state {
					t.Errorf("unexpected visible detail %q", text)
				}
			}
			for _, a := range tt.AccessAll() {
				if strings.Contains(a.Name+a.Value+a.Description, "private data") {
					t.Errorf("accessible tool row exposed a raw field: %+v", a)
				}
			}
		})
	}
}

func TestProcessGroupsAdjacentCategories(t *testing.T) {
	names := []string{"readfile", "writefile", "editfile", "read_image", "filesystem", "listdir", "filesystem", "readfile", "http", "http",
		"mcp__example__a", "mcp__example__b", "x", "y", "y", "skill_load", "skill_load", "skill_start", "skill_start", "spawn", "spawn", "", ""}
	entries := make([]*timeline.Entry, len(names))
	for i, name := range names {
		entries[i] = &timeline.Entry{ID: fmt.Sprint(i), Kind: timeline.KindTool, Tool: name}
	}
	entries[4].ToolParams, entries[6].ToolParams = map[string]any{"action": "stat"}, map[string]any{"action": "mkdir"}
	entries[8].ToolParams, entries[9].ToolParams = map[string]any{"method": "GET"}, map[string]any{"method": "POST"}
	rows := BuildRows(entries)
	want := []int{4, 3, 1, 2, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1}
	if len(rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(rows), len(want))
	}
	if rows[0].category != processFiles || rows[1].category != processFilesystem || rows[3].category != processNetwork {
		t.Fatalf("misclassified groups: %+v", rows)
	}
	start := 0
	for i, size := range want {
		if !slices.Equal(rows[i].Tools, entries[start:start+size]) {
			t.Errorf("row %d doesn't match entries %d–%d", i, start, start+size-1)
		}
		start += size
	}
}

func TestProcessGroupsExecActions(t *testing.T) {
	var entries []*timeline.Entry
	for i, params := range []map[string]any{{"action": "run"}, {"background": true}, {"action": "status"}, {"action": "stop"}} {
		entries = append(entries, &timeline.Entry{ID: fmt.Sprint(i), Kind: timeline.KindTool, Tool: "exec", ToolParams: params})
	}
	rows := BuildRows(entries)
	if len(rows) != 1 || !slices.Equal(rows[0].Tools, entries) {
		t.Fatalf("exec actions did not group: %+v", rows)
	}
}

func TestProcessSnapshotChildrenStayInSubtaskRows(t *testing.T) {
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Messages: []protocol.SnapshotMessage{
			{Role: "tool", ToolCallID: "spawn:missing:orphan", ToolStatus: "completed"},
			{Role: "tool", ToolCallID: "parent", ToolStatus: "failed"},
			{Role: "assistant", Content: "Intervening reply", ToolCalls: []protocol.SnapshotToolCall{{ID: "spawn:parent:child", Name: "readfile"}}},
			{Role: "tool", ToolCallID: "spawn:parent:child", ToolStatus: "completed"},
		},
	})
	rows := BuildRows(tl.Entries())
	if len(rows) != 3 || rows[0].subtaskRoot != nil || len(rows[0].children) != 1 || rows[1].category != processSubtask ||
		rows[1].subtaskRoot == nil || rows[1].subtaskRoot.ToolStatus != timeline.ToolFailed || len(rows[1].children) != 1 || rows[1].children[0].ToolStatus != timeline.ToolDone ||
		rows[2].Entry.Text != "Intervening reply" {
		t.Fatalf("snapshot projection did not preserve child containment and order: %+v", rows)
	}
}

// detailLabels 是展开面板固定的字段名，不属于工具输出。
func detailLabels(msg locales.Messages) []string {
	return []string{
		msg.ProcessDetailPath(), msg.ProcessDetailSource(), msg.ProcessDetailTarget(),
		msg.ProcessDetailRange(), msg.ProcessDetailMode(), msg.ProcessDetailScope(),
		msg.ProcessDetailFlags(), msg.ProcessDetailURL(), msg.ProcessDetailParams(),
		msg.ProcessDetailNoExtra(), msg.ProcessDetailAll(), msg.ProcessDetailWriteMode(),
	}
}
