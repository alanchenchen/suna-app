package ui

import (
	"reflect"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

func TestHistoryProjectionTracksStructuralAndTextChanges(t *testing.T) {
	v := NewTimelineView()
	tl := timeline.New()
	push := func(method, params string) {
		t.Helper()
		tl.HandleNotification(protocol.Notification{Method: method, Params: []byte(params)})
	}
	check := func() []Row {
		t.Helper()
		rows := v.history(tl)
		if want := BuildRows(tl.Entries()); len(rows) != len(want) || (len(rows) != 0 && !reflect.DeepEqual(rows, want)) {
			t.Fatal("cached projection differs from a fresh projection")
		}
		return rows
	}
	push(protocol.NotifyAgentToolStart, `{"id":"tool","tool":"readfile","params":{"path":"notes.md"}}`)
	push(protocol.NotifyAgentDelta, `{"kind":"assistant","content":"first"}`)
	rows := check()
	before := rows[1].Entry
	push(protocol.NotifyAgentDelta, `{"kind":"assistant","content":" reply"}`)
	after := check()
	if &after[0] != &rows[0] || before.Text != "first" || after[1].Entry.Text != "first reply" {
		t.Fatal("the delta did not reuse the row buffer or changed a published entry")
	}
	push(protocol.NotifyAgentToolEnd, `{"id":"tool","tool":"readfile"}`)
	push(protocol.NotifyAgentDelta, `{"kind":"assistant","content":" continues"}`)
	rows = check()
	if rows[0].Tools[0].ToolStatus != timeline.ToolDone || rows[1].Entry.Text != "first reply continues" {
		t.Fatal("an earlier tool update was missed between two text frames")
	}
	push(protocol.NotifyAgentUsage, `{"input_tokens":5}`)
	if current := check(); &current[0] != &rows[0] || current[1].Entry != rows[1].Entry {
		t.Fatal("an unrelated update changed the projection")
	}

	// A switch can reset and immediately restore another session between frames.
	tl.Reset("other")
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "other"}, Messages: []protocol.SnapshotMessage{
		{Role: "assistant", Content: "another chat"},
	}})
	check()
	tl.Reset("empty")
	if len(check()) != 0 || v.rows != nil || v.entries != nil {
		t.Fatal("empty timeline retained the previous transcript buffers")
	}
	other := timeline.New()
	other.RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{{Role: "assistant", Content: "new connection"}}})
	if got := v.history(other); len(got) != 1 || got[0].Entry.Text != "new connection" {
		t.Fatal("versions were reused across different timelines")
	}
}
