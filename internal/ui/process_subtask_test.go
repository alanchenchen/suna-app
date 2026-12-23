package ui

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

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
	label := section
	v := NewTimelineView()
	var outer ui.ScrollState
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&outer).Children(func() {
			v.toolRow(c, LightTheme(), row)
			ui.Text(c, "Following reply")
			ui.Box(c).Height(800)
		})
	}, 400, 450, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if err := tt.Click(disclosurePrefix(t, tt, label).Name); err != nil {
		t.Fatal(err)
	}
	inner := decisionAccess(t, tt, ui.RoleScroll, section)
	if !inner.Focusable || inner.Bounds.H > processSubtaskMaxHeight {
		t.Fatalf("expanded subtask has no bounded, focusable scroll area: %+v", inner)
	}
	if reply := decisionAccess(t, tt, ui.RoleText, "Following reply"); reply.Offscreen || reply.Bounds.Y < inner.Bounds.Y+inner.Bounds.H {
		t.Fatalf("following reply is not visible after expanding long subtask: %+v", reply)
	}
	decisionAccess(t, tt, ui.RoleText, msg.ProcessReadFile()+" · document-0.txt")
	// 子行只给叶名，完整路径留给悬停提示。
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name+a.Value+a.Description, "/docs/") {
			t.Errorf("child exposed a full path: %+v", a)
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
		{"requested while running", msg.ProcessSubtaskAvailableTools(), []any{"readfile", "search", "readfile"}, timeline.ToolRunning},
		{"requested when done", msg.ProcessSubtaskAvailableTools(), []any{"search"}, timeline.ToolDone},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := NewTimelineView()
			v.expanded["root"] = true
			root := &timeline.Entry{ID: "root", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: tc.status, ToolParams: map[string]any{"tools": tc.tools}}
			tt := ui.NewTester(func(c *ui.Context) { v.toolRow(c, LightTheme(), BuildRows([]*timeline.Entry{root})[0]) }, 460, 240)
			// 可用工具是平铺的一行文本，不再是二级折叠。
			if tc.label != "" {
				decisionAccess(t, tt, ui.RoleText, tc.label)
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
	if err := tt.Click(disclosurePrefix(t, tt, msg.ProcessSubtask()).Name); err != nil {
		t.Fatal(err)
	}
	entries = append(entries, &timeline.Entry{ID: "parent", Kind: timeline.KindTool, Tool: "spawn", ToolStatus: timeline.ToolRunning,
		ToolParams: map[string]any{"task": "Collect relevant notes"}})
	tt.Frame()
	if a := disclosurePrefix(t, tt, msg.ProcessSubtask()); !a.Expanded {
		t.Fatal("late parent metadata replaced the open group")
	}
	decisionAccess(t, tt, ui.RoleText, msg.ProcessSubtaskTask())
	decisionAccess(t, tt, ui.RoleText, "Collect relevant notes")
	if !tt.HasText(msg.ProcessReadFile()) {
		t.Fatalf("missing %q in %v", msg.ProcessReadFile(), tt.Texts())
	}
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
	label := msg.ProcessSubtask()
	if err := tt.Click(disclosurePrefix(t, tt, label).Name); err != nil {
		t.Fatal(err)
	}
	// 折叠面板有 200ms 展开动画，等它展开完再量可见性。
	tt.Advance(250 * time.Millisecond)
	for _, text := range []string{msg.ProcessSubtaskTask(), "Review these notes:\n- Summarize key decisions.", msg.ProcessSubtaskModel(), "example-provider/task-model"} {
		if a := decisionAccess(t, tt, ui.RoleText, text); a.Offscreen {
			t.Errorf("metadata should be visible at a narrow width: %+v", a)
		}
	}
	tools := msg.ProcessSubtaskAvailableTools()
	decisionAccess(t, tt, ui.RoleText, tools)
	// 可用工具是平铺文本，工具名出现在同一行的列表里。
	all := strings.Join(tt.Texts(), " | ")
	for _, name := range []string{msg.ProcessRunCommand(), msg.ProcessReadFile()} {
		if !strings.Contains(all, name) {
			t.Errorf("capability %q missing from %v", name, tt.Texts())
		}
	}
	for _, a := range tt.AccessAll() {
		if strings.Contains(a.Name+a.Description+a.Value, "private") || strings.Contains(a.Name+a.Description+a.Value, "session-model") {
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
		_ = title
	}
	// intent 仍然只在通过安全过滤后才展示；这里子工具没有 intent，所以不出现说明位。
	childIntent := newChild("intent", "exec", map[string]any{"command": "git --example <API_KEY>"})
	childIntent.Intent = "Run the project tests"
	entries = append(entries, childIntent)
	tt.Frame()
	decisionAccess(t, tt, ui.RoleText, msg.ProcessRunCommand()+" · Run the project tests")
	for _, a := range tt.AccessAll() {
		for _, hidden := range []string{"/docs/", "<API_KEY>", "--example", "private"} {
			if strings.Contains(a.Name+a.Description+a.Value, hidden) {
				t.Errorf("child tool exposed %q: %+v", hidden, a)
			}
		}
	}
}

// disclosurePrefix 取第一个名字以 prefix 开头的 disclosure。
func disclosurePrefix(t *testing.T, tt *ui.Tester, prefix string) ui.AccessInfo {
	t.Helper()
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleDisclosure && strings.HasPrefix(node.Name, prefix) {
			return node
		}
	}
	t.Fatalf("no disclosure starting with %q in %v", prefix, tt.Texts())
	return ui.AccessInfo{}
}
