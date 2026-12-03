package timeline

import "testing"

func TestSkillLoadPublicWire(t *testing.T) {
	tl := New()
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loaded"}`)
	if len(tl.Entries()) != 0 {
		t.Fatal("unattached skill event entered the timeline")
	}
	tl.Reset("s1")
	pushWire(t, tl, "skill.load", `{"name":false,"status":"loading"}`)
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","id":"skill-1","tool":"skill_load","params":{"name":"notes"}}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loading"}`)
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","id":"file-1","tool":"readfile"}`)
	before := tl.Entries()
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loaded"}`)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","id":"skill-1","tool":"skill_load","result":"not for the timeline UI"}`)
	entries := tl.Entries()
	if len(entries) != 2 || entries[0].ID != "skill-1" || entries[1].ID != "file-1" || entries[0].SkillName != "notes" || !entries[0].SkillLoaded || entries[0].ToolStatus != ToolDone {
		t.Fatalf("skill not folded into its own tool position: %+v", entries)
	}
	if before[0].SkillLoaded || before[0].ToolStatus != ToolRunning {
		t.Fatal("published entry was mutated")
	}
}

func TestStandaloneSkillLoadsPreserveOrderAndDoNotStayPending(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"tool"}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loading"}`)
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","id":"file-1","tool":"readfile"}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loaded"}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loading"}`)
	pushWire(t, tl, "skill.load", `{"name":"images"}`)
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`)
	entries := tl.Entries()
	if len(entries) != 4 || entries[0].Kind != KindSkillLoad || entries[0].ToolStatus != ToolDone ||
		entries[1].ID != "file-1" || entries[2].SkillName != "notes" || entries[2].ToolStatus != ToolUnknown ||
		entries[3].SkillName != "images" || entries[3].ToolStatus != ToolUnknown {
		t.Fatalf("bad standalone skill lifecycle: %+v", entries)
	}
}

func TestSkillLoadDoesNotAssignAmbiguousStatus(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","id":"call-a","tool":"skill_load","params":{"name":"notes"}}`)
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","id":"call-b","tool":"skill_load","params":{"name":"notes"}}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loading"}`)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","id":"call-b","tool":"skill_load","error":true}`)
	pushWire(t, tl, "skill.load", `{"name":"notes","status":"loaded"}`)
	entries := tl.Entries()
	if len(entries) != 3 || entries[2].Kind != KindSkillLoad || entries[2].ToolStatus != ToolDone || entries[0].SkillLoaded || entries[1].SkillLoaded {
		t.Fatalf("ambiguous event assigned to a tool, not its own row: %+v", entries)
	}
}
