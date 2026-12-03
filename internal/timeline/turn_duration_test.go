package timeline

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestTurnDurationUsesLiveLifecycleExactlyOnce(t *testing.T) {
	for _, state := range []protocol.AgentRunState{protocol.AgentRunDone, protocol.AgentRunFailed, protocol.AgentRunCancelled} {
		t.Run(string(state), func(t *testing.T) {
			tl := New()
			tl.Reset("s1")
			const model = `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`
			if err := tl.sendUserMessage("u1", []protocol.MessagePart{{Type: "text", Text: "question"}}, func() error {
				pushWire(t, tl, "agent.run", model)
				start := tl.Run().StartedAt
				if start.IsZero() {
					t.Fatal("live running has no start")
				}
				pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"retrying","attempt":2,"elapsed_ms":86400000}`)
				pushWire(t, tl, "agent.run", model)
				if got := tl.Run().StartedAt; got != start {
					t.Fatalf("retry reset start: got %v, want %v", got, start)
				}
				pushWire(t, tl, "agent.delta", `{"session_id":"s1","kind":"assistant","content":"fast reply"}`)
				if state == protocol.AgentRunCancelled {
					pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"cancelling"}`)
				}
				pushWire(t, tl, "agent.run", `{"session_id":"other","run_id":"r1","state":"done"}`)
				pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"other","state":"done"}`)
				if rows := tl.Entries(); len(rows) != 1 || !rows[0].Streaming {
					t.Fatalf("unmatched terminal affected current output: %+v", rows)
				}
				end := notify(t, protocol.NotifyAgentRun, protocol.AgentRunParams{
					SessionID: "s1", RunID: "r1", State: state, ElapsedMs: 86400000,
				})
				tl.HandleNotification(end)
				rows := tl.Entries()
				if len(rows) != 2 || rows[0].Streaming || rows[0].EndedAt.IsZero() {
					t.Fatalf("terminal did not close the reply before appending the marker: %+v", rows)
				}
				marker := rows[1]
				if marker.Kind != KindTurnDuration || marker.Text != "" || marker.Streaming || marker.ID == "" {
					t.Fatalf("expected a typed elapsed marker, got %+v", marker)
				}
				if want := rows[0].EndedAt.Sub(start); marker.TurnDuration != want {
					t.Fatalf("elapsed = %v, want %v from live start and end", marker.TurnDuration, want)
				}
				tl.HandleNotification(end)
				if got := tl.Entries(); len(got) != 2 || got[1] != marker {
					t.Fatalf("duplicate terminal modified marker: %+v", got)
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if got := tl.Entries(); len(got) != 3 || got[0].Kind != KindUser || got[1].Kind != KindAssistant || got[2].Kind != KindTurnDuration {
				t.Fatalf("send response reordered fast output: %+v", got)
			}
		})
	}
}

func TestTurnDurationOmittedWithoutIdentifiedLiveEndpoints(t *testing.T) {
	const running = `{"run_id":"r1","state":"running","phase":"model"}`
	const finished = `{"run_id":"r1","state":"done","elapsed_ms":5000}`
	for _, tc := range []struct {
		name     string
		snapshot bool
		events   []string
	}{
		{name: "terminal only", events: []string{finished}},
		{name: "first observed retry", events: []string{`{"run_id":"r1","state":"retrying","elapsed_ms":5000}`, running, finished}},
		{name: "snapshot then next model request", snapshot: true, events: []string{running, finished}},
		{name: "unidentified start", events: []string{`{"state":"running","phase":"model"}`, running, finished}},
		{name: "unidentified end", events: []string{running, `{"state":"done","elapsed_ms":5000}`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tl := New()
			snapshot := &protocol.SessionSnapshot{
				Session:  protocol.SessionInfo{ID: "s1"},
				Messages: []protocol.SnapshotMessage{{Role: "assistant", Content: "history"}},
			}
			if tc.snapshot {
				snapshot.CurrentRun = &protocol.CurrentRunView{
					RunID: "r1", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseModel,
				}
			}
			tl.RestoreSnapshot(snapshot)
			for _, event := range tc.events {
				pushWire(t, tl, "agent.run", event)
			}
			if got := tl.Entries(); len(got) != 1 || got[0].Kind != KindAssistant || got[0].Text != "history" {
				t.Fatalf("unexpected marker or change to history: %+v", got)
			}
		})
	}
}

func TestTurnDurationOmitsRunAlreadyStreamingAtFirstRunningEvent(t *testing.T) {
	tl := New()
	pushWire(t, tl, "agent.delta", `{"run_id":"r1","kind":"assistant","content":"early output"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.delta", `{"run_id":"r1","kind":"assistant","content":"later output"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"done"}`)
	if got := tl.Entries(); len(got) != 2 || got[0].Kind != KindAssistant || got[1].Kind != KindAssistant {
		t.Fatalf("a later model request must not start the turn clock: %+v", got)
	}
}

func TestTurnDurationReplacementDoesNotUsePreviousRunStart(t *testing.T) {
	tl := New()
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.delta", `{"kind":"assistant","content":"first answer"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r2","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r1","state":"done"}`)
	if len(tl.Entries()) != 1 {
		t.Fatal("replaced run produced an elapsed marker")
	}
	start := tl.Run().StartedAt
	pushWire(t, tl, "agent.delta", `{"kind":"assistant","content":"second answer"}`)
	pushWire(t, tl, "agent.run", `{"run_id":"r2","state":"done"}`)
	got := tl.Entries()
	if len(got) != 3 || got[2].Kind != KindTurnDuration || got[2].TurnDuration != got[1].EndedAt.Sub(start) {
		t.Fatalf("expected only the second run's elapsed marker: %+v", got)
	}
}
