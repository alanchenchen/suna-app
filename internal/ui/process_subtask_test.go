package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestProcessSubtaskDetailsScrollWithinTimeline(t *testing.T) {
	msg := locales.In("en")
	parent := &timeline.Entry{ID: "parent", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: timeline.ToolDone}
	entries := []*timeline.Entry{parent, {ID: "reply", Kind: timeline.KindAssistant}}
	for i := range 100 {
		name := "readfile"
		if i == 99 {
			name = "editfile"
		}
		entries = append(entries, &timeline.Entry{
			ID: fmt.Sprintf("child-%d", i), Kind: timeline.KindTool, Tool: name, SubtaskParent: "parent", ToolStatus: timeline.ToolDone,
			ToolParams: map[string]any{"path": fmt.Sprintf("/docs/document-%d.txt", i)},
		})
	}
	row := BuildRows(entries)[0]
	section := msg.ProcessSubtask()
	label := section + " · " + msg.ActionDone()
	v := NewTimelineView()
	var outer ui.ScrollState
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&outer).Children(func() {
			v.toolRow(c, LightTheme(), row)
			ui.Text(c, "Following reply")
			ui.Box(c).Height(800)
		})
	}, 400, 450, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	inner := decisionAccess(t, tt, ui.RoleScroll, section)
	if !inner.Focusable || inner.Bounds.H != processSubtaskMaxHeight {
		t.Fatalf("expanded subtask has no bounded, focusable scroll area: %+v", inner)
	}
	if reply := decisionAccess(t, tt, ui.RoleText, "Following reply"); reply.Offscreen || reply.Bounds.Y < inner.Bounds.Y+inner.Bounds.H {
		t.Fatalf("following reply is not visible after expanding long subtask: %+v", reply)
	}
	decisionAccess(t, tt, ui.RoleText, msg.ProcessReadFile()+" · document-0.txt")
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDisclosure && a.Name != label || strings.Contains(a.Name+a.Value+a.Description, "/docs/") {
			t.Errorf("child exposed path or nested disclosure: %+v", a)
		}
	}
	x, y := inner.Bounds.X+10, inner.Bounds.Y+10
	tt.Scroll(x, y, 0, 120)
	if outer.Y != 0 {
		t.Fatalf("scrolling inside subtask moved the timeline by %v", outer.Y)
	}
	tt.Key(0, ui.KeyTab)
	if !decisionAccess(t, tt, ui.RoleScroll, section).Focused {
		t.Fatal("subtask scroll area is not reachable by keyboard")
	}
	tt.Key(0, ui.KeyEnd)
	if last := decisionAccess(t, tt, ui.RoleText, msg.ProcessEditFile()+" · document-99.txt"); last.Offscreen || outer.Y != 0 {
		t.Fatalf("keyboard scrolling did not expose the end of the detail without moving the timeline: %+v", last)
	}
	tt.Scroll(x, y, 0, 120)
	if outer.Y == 0 {
		t.Fatal("at the end of subtask detail, scrolling must still reach the timeline")
	}
	row.children = row.children[:1]
	outer.Y = 0
	tt.Frame()
	if short := decisionAccess(t, tt, ui.RoleScroll, section); short.Bounds.H <= 0 || short.Bounds.H >= inner.Bounds.H {
		t.Fatalf("short subtasks must not fill the maximum height: %+v", short)
	}
}

func TestProcessSubtaskCapabilitiesAreStructuredAndDoNotInventGrants(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct {
		name, label string
		tools       any
		status      timeline.ToolStatus
	}{
		{"missing", "", nil, timeline.ToolDone},
		{"invalid list", "", []any{"search", map[string]any{"token": "private data"}}, timeline.ToolFailed},
		{"not a capability", "", []any{"readfile", "private data"}, timeline.ToolFailed},
		{"explicit empty", "", []any{}, timeline.ToolDone},
		{"requested while running", msg.ProcessSubtaskRequestedTools("2"), []any{"readfile", "search", "readfile"}, timeline.ToolRunning},
		{"requested when done", msg.ProcessSubtaskRequestedTools("1"), []any{"search"}, timeline.ToolDone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewTimelineView()
			v.expanded["root"] = true
			root := &timeline.Entry{ID: "root", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: tc.status, ToolParams: map[string]any{"tools": tc.tools}}
			tt := ui.NewTester(func(c *ui.Context) { v.toolRow(c, LightTheme(), BuildRows([]*timeline.Entry{root})[0]) }, 460, 240)
			if tc.label != "" {
				if trigger := decisionAccess(t, tt, ui.RoleDisclosure, tc.label); trigger.Expanded {
					t.Error("capability disclosure should start closed")
				}
			} else {
				for _, node := range tt.AccessAll() {
					if node.Role == ui.RoleDisclosure {
						t.Fatalf("no disclosure expected: %+v", node)
					}
				}
			}
			for _, text := range tt.Texts() {
				if strings.Contains(text, "private data") || (text != tc.label && strings.HasPrefix(text, "Tools ")) {
					t.Errorf("unexpected capability feedback %q", text)
				}
			}
		})
	}
}

func TestProcessSubtaskLateRootKeepsExpansion(t *testing.T) {
	msg := locales.In("en")
	child := &timeline.Entry{ID: "child", Kind: timeline.KindTool, Tool: "readfile", SubtaskParent: "parent", ToolStatus: timeline.ToolDone}
	entries := []*timeline.Entry{child, {ID: "reply", Kind: timeline.KindAssistant}}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) { v.toolRow(c, LightTheme(), BuildRows(entries)[0]) }, 460, 240)
	if err := tt.Click(msg.ProcessSubtask() + " · " + msg.ToolStatusUnknown()); err != nil {
		t.Fatal(err)
	}
	entries = append(entries, &timeline.Entry{ID: "parent", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: timeline.ToolRunning,
		ToolParams: map[string]any{"task": "Collect relevant notes"}})
	tt.Frame()
	if a := decisionAccess(t, tt, ui.RoleDisclosure, msg.ProcessSubtask()+" · "+msg.PhaseExecuting()); !a.Expanded {
		t.Fatal("late parent metadata replaced the open group")
	}
	decisionAccess(t, tt, ui.RoleText, msg.ProcessSubtaskTask())
	decisionAccess(t, tt, ui.RoleText, "Collect relevant notes")
	decisionAccess(t, tt, ui.RoleText, msg.ProcessReadFile())
}

func TestProcessSubtaskFromPublicAttachSnapshot(t *testing.T) {
	const fixture = `{
	  "session": {"id":"attached","model_ref":"example-provider/session-model"},
	  "messages": [
	    {"role":"assistant","tool_calls":[{"id":"parent","name":"spawn","arguments":"{\"task\":\"Review these notes:\\n- Summarize key decisions.\",\"model\":\"example-provider/task-model\",\"tools\":[\"exec\",\"readfile\"],\"context\":\"private subtask context\"}","intent":"private intention"}]},
	    {"role":"tool","tool_call_id":"parent","tool_status":"completed","content":"private result"},
	    {"role":"assistant","observed_tools":[{"name":"spawn","intent":"private compressed intention","status":"completed"}]}
	  ]
	}`
	var snapshot protocol.SessionSnapshot
	if err := json.Unmarshal([]byte(fixture), &snapshot); err != nil {
		t.Fatal(err)
	}
	line := timeline.New()
	line.RestoreSnapshot(&snapshot)
	rows := BuildRows(line.Entries())
	if len(rows) != 2 {
		t.Fatalf("expected expanded candidate and compacted spawn rows, got %+v", rows)
	}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			for _, row := range rows {
				v.toolRow(c, LightTheme(), row)
			}
		})
	}, 260, 350)
	tt.SetLocale("zh-Hans")
	msg := locales.In("zh-Hans")
	label := msg.ProcessSubtask() + " · " + msg.ActionDone()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{msg.ProcessSubtaskTask(), "Review these notes:\n- Summarize key decisions.", msg.ProcessSubtaskModel(), "example-provider/task-model"} {
		if a := decisionAccess(t, tt, ui.RoleText, text); a.Offscreen {
			t.Errorf("metadata should be visible at a narrow width: %+v", a)
		}
	}
	tools := msg.ProcessSubtaskRequestedTools("2")
	if err := tt.Click(tools); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{msg.ProcessRunCommand(), msg.ProcessReadFile()} {
		decisionAccess(t, tt, ui.RoleListItem, name)
	}
	for _, a := range tt.AccessAll() {
		if (a.Role == ui.RoleDisclosure && a.Name != label && a.Name != tools) || strings.Contains(a.Name+a.Description+a.Value, "private") || strings.Contains(a.Name+a.Description+a.Value, "session-model") {
			t.Errorf("attach should not expose private text or invent metadata: %+v", a)
		}
	}
}

func TestProcessSubtaskChildrenOnlyShowSafeFlatSummaries(t *testing.T) {
	msg := locales.In("en")
	newChild := func(id, tool string, params map[string]any) *timeline.Entry {
		return &timeline.Entry{ID: id, Kind: timeline.KindTool, Tool: tool, ToolStatus: timeline.ToolDone, SubtaskParent: "root", ToolParams: params}
	}
	parent := &timeline.Entry{ID: "root", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: timeline.ToolDone}
	entries := []*timeline.Entry{parent,
		newChild("read", "readfile", map[string]any{"path": "/docs/notes.txt"}),
		newChild("hidden", "readfile", map[string]any{"path": "/docs/.env"}),
		newChild("exec", "exec", map[string]any{"command": "git --example <API_KEY>"}),
		newChild("job", "exec", map[string]any{"action": "status", "job_id": "private ID"}),
	}
	v := NewTimelineView()
	v.expanded[parent.ID] = true
	tt := ui.NewTester(func(c *ui.Context) { v.toolRow(c, LightTheme(), BuildRows(entries)[0]) }, 460, 240)
	for _, title := range []string{msg.ProcessReadFile() + " · notes.txt", msg.ProcessReadFile(), msg.ProcessRunCommand(), msg.ProcessCheckJob()} {
		decisionAccess(t, tt, ui.RoleText, title)
	}
	// intent 仍然只在通过安全过滤后才展示；这里子工具没有 intent，所以不出现说明位。
	childIntent := newChild("intent", "exec", map[string]any{"command": "git --example <API_KEY>"})
	childIntent.Intent = "Run the project tests"
	entries = append(entries, childIntent)
	tt.Frame()
	decisionAccess(t, tt, ui.RoleText, msg.ProcessRunCommand()+" · Run the project tests")
	for _, a := range tt.AccessAll() {
		if a.Role == ui.RoleDisclosure && a.Name != msg.ProcessSubtask()+" · "+msg.ActionDone() {
			t.Errorf("child tool should not be expandable: %+v", a)
		}
		for _, hidden := range []string{"/docs/", ".env", "<API_KEY>", "--example", "private"} {
			if strings.Contains(a.Name+a.Description+a.Value, hidden) {
				t.Errorf("child tool exposed %q: %+v", hidden, a)
			}
		}
	}
}
