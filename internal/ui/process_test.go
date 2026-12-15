package ui

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestProcessFlowPublicWireOrder(t *testing.T) {
	a, server := connectFake(t)
	_ = prepareComposerChat(t, a, server)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	push := func(method, raw string) { server.Push(method, json.RawMessage(raw)) }
	push("agent.delta", `{"kind":"reasoning","content":"Thinking details"}`)
	push("agent.tool_start", `{"id":"e1","tool":"exec","intent":"arbitrary intention","params":{"command":"<API_KEY>"}}`)
	push("agent.tool_start", `{"id":"e2","tool":"exec","params":{"action":"status","job_id":"00000000-0000-4000-8000-000000000001"}}`)
	push("agent.tool_end", `{"id":"e1","tool":"exec","result":"private result payload"}`)
	push("agent.tool_end", `{"id":"e2","tool":"exec"}`)
	push("agent.tool_start", `{"id":"f1","tool":"readfile","params":{"path":"/example-folder/a-notes.txt"}}`)
	push("agent.tool_end", `{"id":"f1","tool":"readfile"}`)
	push("agent.tool_start", `{"id":"e3","tool":"exec","params":{"command":"private command"}}`)
	push("agent.tool_end", `{"id":"e3","tool":"exec"}`)
	push("agent.tool_start", `{"id":"s1","tool":"skill_load","params":{"name":"notes"}}`)
	push("skill.load", `{"name":"notes","status":"loading"}`)
	push("skill.load", `{"name":"notes","status":"loaded"}`)
	push("agent.tool_end", `{"id":"s1","tool":"skill_load","result":"raw skill instructions"}`)
	task := "Find the relevant notes.\n- Summarize the decisions."
	push("agent.tool_start", `{"id":"p1","tool":"spawn","params":{"task":"Find the relevant notes.\n- Summarize the decisions.","model":"example-provider/model","tools":["search","readfile","mcp__example__some_extension","search"],"context":"private subtask context"}}`)
	push("agent.tool_start", `{"id":"spawn:p1:c1","tool":"search","params":{"path":"/docs/child-notes.txt","pattern":"needle"}}`)
	push("agent.tool_end", `{"id":"spawn:p1:c1","tool":"search"}`)
	push("agent.tool_start", `{"id":"spawn:p1:c2","tool":"readfile","params":{"path":"/docs/child-second.txt"}}`)
	push("agent.tool_end", `{"id":"spawn:p1:c2","tool":"readfile"}`)
	push("agent.delta", `{"kind":"assistant","content":"An intervening reply"}`)
	push("agent.tool_start", `{"id":"spawn:p1:c3","tool":"readfile","params":{"path":"/docs/child-late.txt"}}`)
	push("agent.tool_end", `{"id":"spawn:p1:c3","tool":"readfile"}`)
	push("agent.tool_start", `{"id":"spawn:p1:c4","tool":"search","params":{"path":"/docs/child-failed.txt"}}`)
	push("agent.tool_end", `{"id":"spawn:p1:c4","tool":"search","error":true}`)
	push("agent.tool_end", `{"id":"p1","tool":"spawn","result":"private subtask report"}`)
	push("agent.delta", `{"kind":"assistant","content":"The final reply"}`)
	waitFor(t, func() bool {
		entries := a.Timeline().Entries()
		return len(entries) > 0 && entries[len(entries)-1].Text == "The final reply"
	}, "fake Runtime events didn't reach the timeline")

	rows := BuildRows(a.Timeline().Entries())
	if len(rows) != 9 || len(rows[2].Tools) != 2 || len(rows[6].children) != 4 || rows[6].subtaskRoot == nil ||
		rows[7].Entry == nil || rows[7].Entry.Text != "An intervening reply" || rows[8].Entry == nil || rows[8].Entry.Text != "The final reply" {
		t.Fatalf("expected user, reasoning, commands, file, command, skill, subtask, and two replies; got %+v", rows)
	}
	if !rows[5].Tools[0].SkillLoaded {
		t.Fatal("public skill event did not arrive through App to the existing timeline row")
	}
	msg := locales.In("en")
	// 单条前台 exec 现在可展开看完整命令，所以多一个 disclosure。
	// 单工具现在都能展开：思考、命令组、读文件、运行命令、子任务都是 disclosure。
	wantOrder := []string{msg.ProcessReasoningDone(), msg.ToolGroupCommands(2),
		msg.ProcessReadFile() + " · a-notes.txt", msg.ProcessRunCommand(), msg.ProcessSubtask()}
	tester.Frame()
	tester.Advance(time.Second)
	var disclosures []ui.AccessInfo
	for _, node := range tester.AccessAll() {
		if node.Role == ui.RoleDisclosure {
			disclosures = append(disclosures, node)
		}
	}
	if len(disclosures) != len(wantOrder) {
		t.Fatalf("disclosures = %+v; want %q", disclosures, wantOrder)
	}
	for i, disclosure := range disclosures {
		if !strings.HasPrefix(disclosure.Name, wantOrder[i]) || !disclosure.Focusable || disclosure.Expanded || disclosure.Bounds.H > 30 ||
			(i > 0 && (disclosure.Bounds.Y <= disclosures[i-1].Bounds.Y || disclosure.Bounds.X != disclosures[i-1].Bounds.X)) {
			t.Fatalf("disclosure %d out of order, alignment or layout: %+v", i, disclosure)
		}
	}
	reply := decisionAccess(t, tester, ui.RoleText, "An intervening reply")
	// 最后一条仍在流式接收，末尾可能带闪烁光标；光标只是装饰，不参与顺序断言。
	final := decisionAccess(t, tester, ui.RoleText, "The final reply"+streamingCursorAt(tester))
	// 最后一个 disclosure 是子任务；回复必须排在它后面。
	last := disclosures[len(disclosures)-1]
	if reply.Bounds.Y <= last.Bounds.Y || final.Bounds.Y <= reply.Bounds.Y {
		t.Fatalf("replies must follow the anchored subtask in order: %+v, %+v", reply, final)
	}
	if tester.HasText("Thinking details") || tester.HasText(msg.ProcessCheckJob()) || tester.HasText(task) || tester.HasText("example-provider/model") {
		t.Fatal("a disclosure exposed its detail by default")
	}
	for _, text := range []string{msg.ProcessSkillNamed("notes"), msg.ProcessSkillLoaded()} {
		decisionAccess(t, tester, ui.RoleText, text)
	}
	// 读文件行现在也是 disclosure，标题里带叶名和状态。
	decisionAccess(t, tester, ui.RoleDisclosure, msg.ProcessReadFile()+" · a-notes.txt · "+msg.ActionDone())
	// 展开命令分组和子任务；单条 exec 的完整命令默认收起，不在这里展开。
	for _, want := range []string{msg.ToolGroupCommands(2), msg.ProcessSubtask()} {
		d := disclosurePrefix(t, tester, want)
		if err := tester.Click(d.Name); err != nil {
			t.Fatal(err)
		}
		if a := decisionAccess(t, tester, ui.RoleDisclosure, d.Name); !a.Expanded {
			t.Fatalf("did not expand %q", d.Name)
		}
	}
	capabilityLabel := msg.ProcessSubtaskAvailableTools()
	for _, text := range []string{msg.ProcessRunCommand(), msg.ProcessCheckJob(), msg.ProcessSearch() + ` · "needle"`,
		msg.ProcessReadFile() + " · child-second.txt", msg.ProcessFailed(), capabilityLabel, msg.ProcessSubtaskTask(), task,
		msg.ProcessSubtaskModel(), "example-provider/model"} {
		if !tester.HasText(text) {
			t.Errorf("missing structured detail %q in %q", text, tester.Texts())
		}
	}
	assertHidden := func() {
		t.Helper()
		allText := strings.Join(tester.Texts(), "\n")
		// 完整命令是用户主动展开要看的，不算泄露；
		// 这里只防止结果正文、意图、搜索词、技能内容和完整路径进入时间线。
		for _, hidden := range []string{"arbitrary intention", "private result payload", "raw skill instructions",
			"/docs/", "private subtask report", "private subtask context", "mcp__example__some_extension", "/example-folder"} {
			if strings.Contains(allText, hidden) || slices.ContainsFunc(tester.AccessAll(), func(a ui.AccessInfo) bool { return strings.Contains(a.Name+a.Description+a.Value, hidden) }) {
				t.Errorf("expanded timeline leaked %q", hidden)
			}
		}
	}
	assertHidden()
	if err := tester.Click(disclosures[1].Name); err != nil {
		t.Fatal(err)
	}
	// 可用工具是平铺文本：一次展开就能看到全部，不再二级折叠。
	decisionAccess(t, tester, ui.RoleText, capabilityLabel)
	all := strings.Join(tester.Texts(), " | ")
	for _, name := range []string{msg.ProcessSearch(), msg.ProcessReadFile(), "Some extension (Example)"} {
		if !strings.Contains(all, name) {
			t.Errorf("capability %q missing from %v", name, tester.Texts())
		}
	}
	assertHidden()
}

func TestBuildProcessRowsRespectsBoundaries(t *testing.T) {
	entries := []*timeline.Entry{
		{ID: "a", Kind: timeline.KindTool, Tool: "exec"},
		{ID: "s", Kind: timeline.KindSkillLoad, SkillName: "notes"},
		{ID: "b", Kind: timeline.KindTool, Tool: "exec"},
		{ID: "orphan", Kind: timeline.KindTool, Tool: "readfile", SubtaskParent: "unseen"},
		{ID: "c", Kind: timeline.KindTool, Tool: "exec"},
		{ID: "network", Kind: timeline.KindTool, Tool: "http"},
		{ID: "mcp", Kind: timeline.KindTool, Tool: "mcp__example__search"},
		{ID: "unknown", Kind: timeline.KindTool, Tool: "custom-tool"},
	}
	rows := BuildRows(entries)
	want := []processCategory{processCommands, processReasoning, processCommands, processSubtask, processCommands, processNetwork, processExtensions, processOther}
	if len(rows) != len(want) {
		t.Fatalf("missing or combined rows: %+v", rows)
	}
	for i, row := range rows {
		e := row.Entry
		if len(row.Tools) == 1 {
			e = row.Tools[0]
		}
		if e != entries[i] || (row.Entry == nil && row.category != want[i]) {
			t.Errorf("row %d out of order or miscategorized: %+v", i, row)
		}
	}
}

func TestBuildProcessRowsAnchorsSubtasksAtFirstObservation(t *testing.T) {
	tool := func(id, name, parent string) *timeline.Entry {
		return &timeline.Entry{ID: id, Kind: timeline.KindTool, Tool: name, SubtaskParent: parent}
	}
	early := tool("early", "readfile", "p1")
	parent := tool("p1", "spawn", "")
	firstReply := &timeline.Entry{ID: "reply1", Kind: timeline.KindAssistant}
	secondReply := &timeline.Entry{ID: "reply2", Kind: timeline.KindAssistant}
	late1 := tool("late1", "exec", "p1")
	otherParent := tool("p2", "spawn", "")
	late2 := tool("late2", "readfile", "p1")
	command := tool("command", "exec", "")
	otherLate := tool("otherLate", "readfile", "p2")
	last1 := tool("last1", "exec", "")
	last2 := tool("last2", "exec", "")
	entries := []*timeline.Entry{early, firstReply, parent, late1, otherParent, late2, secondReply, command, otherLate, last1, last2}
	before := BuildRows(entries[:2])
	if len(before) != 2 || before[0].Tools[0] != early || before[0].subtaskRoot != nil || before[1].Entry != firstReply {
		t.Fatalf("unexpected first observation: %+v", before)
	}
	want := []Row{
		{Tools: []*timeline.Entry{early}, category: processSubtask, subtaskRoot: parent, children: []*timeline.Entry{early, late1, late2}},
		{Entry: firstReply},
		{Tools: []*timeline.Entry{otherParent}, category: processSubtask, subtaskRoot: otherParent, children: []*timeline.Entry{otherLate}},
		{Entry: secondReply},
		{Tools: []*timeline.Entry{command}, category: processCommands},
		{Tools: []*timeline.Entry{last1, last2}, category: processCommands},
	}
	rows := BuildRows(entries)
	if len(rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(rows), len(want))
	}
	for i, row := range rows {
		w := want[i]
		if row.Entry != w.Entry || row.category != w.category || row.subtaskRoot != w.subtaskRoot ||
			!slices.Equal(row.Tools, w.Tools) || !slices.Equal(row.children, w.children) {
			t.Errorf("row %d = %+v, want %+v", i, row, w)
		}
	}
}

func TestToolTargetAllowsOnlyLocalLeafNames(t *testing.T) {
	for input, want := range map[string]string{
		`C:\docs\notes.txt`:   "notes.txt",
		"./examples/我的笔记.txt": "我的笔记.txt",
		// URL 不是路径，没有可展示的叶子名。
		"https://api.example.com": "",
		// 隐藏文件、凭据文件、带查询串的名字都照实显示：
		// 这些正是用户要确认“到底动了哪个文件”的对象。
		"/docs/.env":             ".env",
		"/docs/.ssh/config":      "config",
		"/docs/credentials.json": "credentials.json",
		"/docs/signing.pem":      "signing.pem",
		"/docs/file?value=test":  "file?value=test",
		"/docs/multiline\nfile":  "",
		"/docs/./":               "",
		"/":                      "",
	} {
		if got := localTargetName(input); got != want {
			t.Errorf("target = %q, want %q", got, want)
		}
	}
}

func TestProcessLabelStartsAtLeftOnWideAndNarrowView(t *testing.T) {
	for _, width := range []int{220, 600} {
		v := NewTimelineView()
		tt := ui.NewTester(func(c *ui.Context) {
			v.toolRow(c, LightTheme(), Row{category: processCommands, Tools: []*timeline.Entry{
				{ID: "command", Tool: "exec", ToolStatus: timeline.ToolGuard, ToolParams: map[string]any{"command": "private command"}, ToolFeedback: timeline.ToolFeedback{JobID: "test-job"}},
			}})
		}, width, 160)
		label := locales.In("en").ProcessRunCommand() + " · " + locales.In("en").ToolGuardWaiting()
		trigger := decisionAccess(t, tt, ui.RoleDisclosure, label)
		if trigger.Bounds.X > 2 || trigger.Bounds.W > float32(width) || trigger.Bounds.W >= 300 || trigger.Bounds.H > 24 {
			t.Fatalf("process trigger is not left-aligned and compact at width %d: %+v", width, trigger.Bounds)
		}
		tt.Key(0, ui.KeyTab)
		tt.Key(0, ui.KeySpace)
		if !decisionAccess(t, tt, ui.RoleDisclosure, label).Expanded {
			t.Fatal("process disclosure did not work by keyboard")
		}
	}
}

func TestProcessElapsedFitsBesideLongFileName(t *testing.T) {
	const width = 220
	elapsed := formatElapsed(locales.In("en"), 12*time.Minute+34*time.Second)
	v := NewTimelineView()
	start := time.Unix(500, 0)
	entry := &timeline.Entry{ID: "file", Tool: "readfile", ToolStatus: timeline.ToolDone,
		ToolStartedAt: start, ToolEndedAt: start.Add(12*time.Minute + 34*time.Second),
		ToolParams: map[string]any{"path": "/docs/an-unusually-long-file-name-that-needs-ellipsis.txt"}}
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).FillWidth().Children(func() {
			v.toolRow(c, LightTheme(), Row{category: processFiles, Tools: []*timeline.Entry{entry}})
			ui.Row(c).FillWidth().Children(func() {
				ui.Text(c, elapsed).Label("reference elapsed").SingleLine().Shrink(0).FontSize(hintFontSize)
			})
		})
	}, width, 120)
	// 单工具主行现在是可展开容器，耗时并进它的 Label：按文本断言。
	_ = decisionAccess(t, tt, ui.RoleText, "reference elapsed")
	if !tt.HasText(elapsed) {
		t.Fatalf("tool duration missing: %v", tt.Texts())
	}
	for _, node := range tt.AccessAll() {
		if node.Role == ui.RoleDisclosure && strings.Contains(node.Name, elapsed) &&
			node.Bounds.W > width {
			t.Fatalf("tool duration pushed the row wide: %+v", node.Bounds)
		}
	}
}

func TestProcessGroupedToolLabelSummarizesProgress(t *testing.T) {
	msg := locales.In("en")
	first := &timeline.Entry{ID: "command", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone}
	second := &timeline.Entry{ID: "job", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolRunning}
	v := NewTimelineView()
	tt := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), BuildRows([]*timeline.Entry{first, second})[0])
	}, 400, 120)
	prefix := msg.ToolGroupCommands(2)
	for _, check := range []struct {
		status timeline.ToolStatus
		label  string
	}{
		{timeline.ToolRunning, prefix + " · " + msg.PhaseExecuting()},
		{timeline.ToolGuard, prefix + " · " + msg.ToolGuardWaiting()},
		// 失败与拒绝不再占状态位，改在标题里计数。
		{timeline.ToolFailed, prefix + " · " + msg.ToolGroupFailed(1)},
		{timeline.ToolDone, prefix},
	} {
		second.ToolStatus = check.status
		tt.Frame()
		if d := decisionAccess(t, tt, ui.RoleDisclosure, check.label); d.Expanded {
			t.Fatalf("unexpected detail in collapsed group: %+v", d)
		}
	}
}

// 一条被拒不代表整组都失败：标题只说构成与异常计数，成员行各自表态。
func TestProcessGroupedRejectionIsCountedNotPainted(t *testing.T) {
	msg := locales.In("en")
	rejected := &timeline.Entry{ID: "rejected", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolRejected,
		ToolParams: map[string]any{"command": "ps -Ao pid"}, GuardReason: "workspace path outside"}
	ok := &timeline.Entry{ID: "ok", Kind: timeline.KindTool, Tool: "exec", ToolStatus: timeline.ToolDone,
		ToolParams: map[string]any{"command": "brew services list"}}
	v := NewTimelineView()
	v.expanded["rejected"] = true
	tt := ui.NewTester(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), BuildRows([]*timeline.Entry{rejected, ok})[0])
	}, 640, 240)
	// 组标题报出异常数量，但不把整组写成「已拒绝」或染成失败色。
	d := decisionAccess(t, tt, ui.RoleDisclosure, msg.ToolGroupCommands(2)+" · "+msg.ToolGroupRejected(1))
	if !d.Expanded {
		t.Fatal("group should be expanded")
	}
	// 成员行保留自己的状态与原因。
	for _, want := range []string{msg.ProcessRejected(), "workspace path outside"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q in %v", want, tt.Texts())
		}
	}
	for _, text := range tt.Texts() {
		if strings.Contains(text, msg.ToolGroupCommands(2)+" · "+msg.ProcessRejected()) {
			t.Fatalf("group title repeated a member status: %q", text)
		}
	}
}

func TestProcessLiveToolElapsedRefreshesWithoutEvents(t *testing.T) {
	msg := locales.In("en")
	entry := &timeline.Entry{ID: "read", Tool: "readfile", ToolStatus: timeline.ToolRunning}
	v := NewTimelineView()
	tt := ui.NewTesterWith(func(c *ui.Context) {
		v.toolRow(c, LightTheme(), Row{category: processFiles, Tools: []*timeline.Entry{entry}})
	}, 400, 120, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if !tt.HasText(msg.PhaseExecuting()) {
		t.Fatalf("missing %q in %v", msg.PhaseExecuting(), tt.Texts())
	}
	entry.ToolStartedAt = tt.Now().Add(-1500 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("1.5s") {
		t.Fatalf("missing 1.5s in %v", tt.Texts())
	}
	tt.Advance(time.Second)
	if !tt.HasText("2.5s") {
		t.Fatalf("missing 2.5s in %v", tt.Texts())
	}
}

func TestReasoningProcessExpansionScrollsWithoutMovingTheTimeline(t *testing.T) {
	msg := locales.In("en")
	v := NewTimelineView()
	entry := &timeline.Entry{ID: "long-reasoning", Kind: timeline.KindReasoning, Text: strings.Repeat("A long line of reasoning.\n", 120)}
	var outer ui.ScrollState
	tt := ui.NewTesterWith(func(c *ui.Context) {
		ui.Scroll(c).Fill().TrackScroll(&outer).Children(func() {
			v.reasoningRow(c, LightTheme(), entry)
			ui.Text(c, "Following reply")
			ui.Box(c).Height(800)
		})
	}, 400, 450, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	if err := tt.Click(msg.ProcessReasoningDone()); err != nil {
		t.Fatal(err)
	}
	inner := decisionAccess(t, tt, ui.RoleScroll, msg.ProcessReasoningDone())
	if !inner.Focusable || inner.Bounds.H <= 0 || inner.Bounds.H > processReasoningMaxHeight {
		t.Fatalf("reasoning is not in a bounded, focusable scroll area: %+v", inner)
	}
	reply := decisionAccess(t, tt, ui.RoleText, "Following reply")
	if reply.Offscreen || reply.Bounds.Y < inner.Bounds.Y+inner.Bounds.H {
		t.Fatalf("following reply is not visible after expanding long reasoning: %+v", reply)
	}
	if !decisionAccess(t, tt, ui.RoleDisclosure, msg.ProcessReasoningDone()).Focused {
		t.Fatal("click did not focus disclosure")
	}
	tt.Key(0, ui.KeyTab)
	if !decisionAccess(t, tt, ui.RoleScroll, msg.ProcessReasoningDone()).Focused {
		t.Fatal("reasoning scroll area is not reachable by keyboard")
	}
	x, y := inner.Bounds.X+10, inner.Bounds.Y+10
	tt.Scroll(x, y, 0, 120)
	if outer.Y != 0 {
		t.Fatalf("scrolling inside reasoning moved the timeline by %v", outer.Y)
	}
	tt.Key(0, ui.KeyEnd)
	if outer.Y != 0 {
		t.Fatalf("keyboard scrolling inside reasoning moved the timeline by %v", outer.Y)
	}
	tt.Scroll(x, y, 0, 120)
	if outer.Y == 0 {
		t.Fatal("at the end of reasoning, scrolling must still reach the timeline")
	}
	entry.Text = "Brief reasoning."
	outer.Y = 0
	tt.Frame()
	if short := decisionAccess(t, tt, ui.RoleScroll, msg.ProcessReasoningDone()); short.Bounds.H <= 0 || short.Bounds.H >= inner.Bounds.H {
		t.Fatalf("short expanded reasoning should not occupy the full scroll height: %+v", short)
	}
}

func TestReasoningProcessRendersMarkdownOnlyWhenExpanded(t *testing.T) {
	msg := locales.In("en")
	v := NewTimelineView()
	entry := &timeline.Entry{ID: "formatted-reasoning", Kind: timeline.KindReasoning,
		Text: "### Plan\n\n- First step\n\n`local code`\n\n![Diagram](https://example.com/diagram.png)"}
	tt := ui.NewTester(func(c *ui.Context) { v.reasoningRow(c, LightTheme(), entry) }, 400, 320)
	tt.SetLocale("en")
	if tt.HasText("First step") {
		t.Fatal("reasoning content appeared before expansion")
	}
	workspaceClick(t, tt, msg.ProcessReasoningDone())
	decisionAccess(t, tt, ui.RoleHeading, "Plan")
	workspaceText(t, tt, "First step")
	workspaceText(t, tt, "local code")
	workspaceText(t, tt, "Diagram")
	if tt.HasText("https://example.com") {
		t.Fatal("image source was exposed instead of its description")
	}
}

func TestReasoningProcessLabelUsesOnlyObservedElapsedTime(t *testing.T) {
	msg := locales.In("zh-Hans")
	start := time.Unix(500, 0)
	entry := &timeline.Entry{Text: strings.Repeat("思", 65)}
	if got := reasoningHeading(msg, entry, start).label(); got != msg.ProcessReasoningDone() {
		t.Fatalf("unknown duration = %q", got)
	}
	entry.StartedAt, entry.EndedAt = start, start.Add(4*time.Second)
	if got := reasoningHeading(msg, entry, start).label(); got != msg.ProcessReasoningDone()+msg.ToolElapsedSuffix(msg.DurationSeconds("4.0")) {
		t.Fatalf("completed duration = %q", got)
	}
	entry.Streaming, entry.EndedAt = true, time.Time{}
	if got := reasoningHeading(msg, entry, start.Add(9*time.Second)).label(); got != msg.ReasoningThinking()+msg.ToolElapsedSuffix(msg.DurationSeconds("9.0")) {
		t.Fatalf("running duration = %q", got)
	}
	entry.StartedAt = time.Time{}
	if got := reasoningHeading(msg, entry, start).label(); got != msg.ReasoningThinking() {
		t.Fatalf("unknown start duration = %q", got)
	}
}
