package timeline

import (
	"errors"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func pushWire(t *testing.T, tl *Timeline, method, params string) {
	t.Helper()
	if !tl.HandleNotification(protocol.Notification{Method: method, Params: []byte(params)}) {
		t.Fatalf("notification not handled: %s", method)
	}
}

func requireStage(t *testing.T, tl *Timeline, stage Stage) *Run {
	t.Helper()
	r := tl.Run()
	if r == nil || r.Stage != stage {
		t.Fatalf("run = %+v, want stage %q", r, stage)
	}
	return r
}

func TestV0323StreamingOrder(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	push := func(method, params string) { t.Helper(); pushWire(t, tl, method, params) }
	const model = `{"session_id":"s1","run_id":"r1","state":"running","phase":"model","can_control":false}`
	push("agent.run", model) // Reservation and first model request both emit running/model.
	initial := requireStage(t, tl, StageWaitingModel)
	push("session.user_message", `{"session_id":"s1","parts":[{"type":"text","text":"question"}]}`)
	push("agent.run", model)
	if r := requireStage(t, tl, StageWaitingModel); r.StartedAt.IsZero() || r.StartedAt != initial.StartedAt || r.StageStartedAt != initial.StageStartedAt {
		t.Fatalf("initial model notification reset the clock: first=%+v now=%+v", initial, r)
	}

	// Daemon batches adjacent text of one kind and sends no run_id on delta.
	push("agent.delta", `{"session_id":"s1","kind":"reasoning","content":"first "}`)
	firstFrame := tl.Entries()[1]
	firstRun := requireStage(t, tl, StageReasoning)
	push("agent.delta", `{"session_id":"s1","kind":"reasoning","content":"thought"}`)
	if r := requireStage(t, tl, StageReasoning); r.StageStartedAt.IsZero() || r.StageStartedAt != firstRun.StageStartedAt {
		t.Fatalf("adjacent reasoning reset stage clock: %+v", r)
	}
	push("agent.delta", `{"session_id":"s1","kind":"assistant","content":"I'll look."}`)
	requireStage(t, tl, StageReplying)
	push("agent.usage", `{"session_id":"s1","duration_ms":1234}`)
	if !tl.Entries()[2].Streaming || tl.LatestUsage().TurnDurationMs != 1234 {
		t.Fatal("usage should be recorded separately without ending the stream")
	}
	push("agent.tool_start", `{"session_id":"s1","id":"t1","tool":"readfile","params":{}}`)
	push("agent.tool_start", `{"session_id":"s1","id":"t2","tool":"list","params":{}}`)
	toolFrame := tl.Entries()[4]
	r := requireStage(t, tl, StageTool)
	if r.Phase != protocol.AgentRunPhaseModel || r.CanControl {
		t.Fatalf("display stage changed wire phase or permission: %+v", r)
	}
	push("agent.tool_end", `{"session_id":"s1","id":"t2","tool":"list","result":"second"}`)
	requireStage(t, tl, StageTool)
	push("agent.tool_end", `{"session_id":"s1","id":"t1","tool":"readfile","result":"first"}`)
	requireStage(t, tl, StageWaitingAfterTool)
	push("agent.run", model)
	requireStage(t, tl, StageWaitingModel)
	push("agent.delta", `{"session_id":"other","kind":"assistant","content":"not ours"}`)
	push("agent.delta", `{"session_id":"s1","kind":"reasoning","content":"second thought"}`)
	requireStage(t, tl, StageReasoning)
	push("agent.delta", `{"session_id":"s1","kind":"assistant","content":"answer "}`)
	push("agent.tool_end", `{"session_id":"s1","id":"t2","tool":"list","result":"duplicate","error":true}`)
	requireStage(t, tl, StageReplying)
	push("agent.delta", `{"session_id":"s1","kind":"assistant","content":"here"}`)
	push("agent.run", `{"session_id":"s1","run_id":"stale","state":"done"}`)
	if !tl.Entries()[6].Streaming {
		t.Fatal("another run's terminal event closed the live answer")
	}
	push("agent.run", `{"session_id":"s1","run_id":"r1","state":"done"}`)
	if r := requireStage(t, tl, ""); r.Active() || r.StartedAt != initial.StartedAt || !r.StageStartedAt.IsZero() {
		t.Fatalf("terminal run = %+v", r)
	}
	push("agent.delta", `{"session_id":"s1","kind":"assistant","content":"too late"}`)

	entries := tl.Entries()
	want := []struct {
		kind Kind
		text string
	}{
		{KindUser, "question"}, {KindReasoning, "first thought"}, {KindAssistant, "I'll look."},
		{KindTool, ""}, {KindTool, ""}, {KindReasoning, "second thought"}, {KindAssistant, "answer here"},
		{KindTurnDuration, ""},
	}
	if len(entries) != len(want) {
		t.Fatalf("got %d rows, want %d", len(entries), len(want))
	}
	ids := make(map[string]bool)
	for i, e := range entries {
		if e.Kind != want[i].kind || e.Text != want[i].text || e.Streaming || e.ID == "" || ids[e.ID] {
			t.Fatalf("row %d = %+v, want %v with unique ID and no live cursor", i, e, want[i])
		}
		ids[e.ID] = true
		if e.Kind == KindReasoning || e.Kind == KindAssistant {
			if e.StartedAt.IsZero() || e.EndedAt.IsZero() || e.EndedAt.Before(e.StartedAt) {
				t.Fatalf("row %d missing observed timestamps: %+v", i, e)
			}
		}
	}
	if entries[3].ID != "t1" || entries[3].ToolStatus != ToolDone || entries[4].ID != "t2" || entries[4].ToolStatus != ToolDone {
		t.Fatal("tool results moved their rows or overwrote a settled result")
	}
	if got, want := entries[7].TurnDuration, entries[6].EndedAt.Sub(initial.StartedAt); got != want {
		t.Fatalf("turn duration = %v, want %v from initial running through terminal", got, want)
	}
	if firstFrame.ID != entries[1].ID || firstFrame.Text != "first " || !firstFrame.Streaming || !firstFrame.EndedAt.IsZero() ||
		firstRun.Stage != StageReasoning || toolFrame.ToolStatus != ToolRunning || !toolFrame.ToolEndedAt.IsZero() {
		t.Fatal("later notifications mutated an already published frame")
	}
}

func TestV0323RoleAndRequestBoundaries(t *testing.T) {
	tl := New()
	var flushes int
	tl.SetOnChange(func() { flushes++; _ = tl.Entries() })
	push := func(method, params string) { t.Helper(); pushWire(t, tl, method, params) }
	const model = `{"run_id":"r1","state":"running","phase":"model"}`
	push("agent.run", model)
	push("agent.delta", `{"kind":"assistant","content":"one"}`)
	push("session.user_message", `{"run_id":"r1","message_id":"steered","parts":[{"type":"text","text":"more"}]}`)
	push("agent.run", model)
	push("agent.delta", `{"kind":"assistant","content":"two"}`)
	push("agent.delta", `{"kind":"reasoning","content":"think"}`)
	push("agent.delta", `{"kind":"assistant","content":"three"}`)
	push("agent.run", model)
	push("agent.delta", `{"kind":"assistant","content":"four"}`)
	if flushes != 0 {
		t.Fatal("notifications flushed before the caller's batch boundary")
	}
	tl.Flush()
	tl.Flush()
	if flushes != 1 {
		t.Fatalf("flush callbacks = %d, want one", flushes)
	}
	entries := tl.Entries()
	var got []string
	for i, e := range entries {
		got = append(got, string(e.Kind)+":"+e.Text)
		if e.Streaming != (i == len(entries)-1) {
			t.Fatalf("unexpected streaming flag on row %d: %+v", i, e)
		}
	}
	if got := strings.Join(got, "|"); got != "assistant:one|user:more|assistant:two|reasoning:think|assistant:three|assistant:four" {
		t.Fatalf("role/request groups = %s", got)
	}
}

func TestV0323SendResponseAfterDelta(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	var before *Entry
	if err := tl.sendUserMessage("u1", []protocol.MessagePart{{Type: "text", Text: "question"}}, func() error {
		pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model","can_control":true}`)
		pushWire(t, tl, "agent.delta", `{"session_id":"s1","kind":"assistant","content":"fast "}`)
		before = tl.Entries()[0]
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	pushWire(t, tl, "agent.delta", `{"session_id":"s1","kind":"assistant","content":"reply"}`)
	got := tl.Entries()
	if len(got) != 2 || got[0].ID != "u1" || got[0].Kind != KindUser || got[0].Text != "question" ||
		got[1].ID != before.ID || got[1].Text != "fast reply" || !got[1].Streaming || before.Text != "fast " {
		t.Fatalf("send response interrupted or reordered earlier output: %+v", got)
	}
	denied := errors.New("send rejected")
	if err := tl.sendUserMessage("u2", []protocol.MessagePart{{Type: "text", Text: "not sent"}}, func() error { return denied }); err != denied || len(tl.Entries()) != 2 {
		t.Fatal("failed send inserted an unaccepted user message")
	}
}

func TestToolEndAfterNewStreamUpdatesInPlace(t *testing.T) {
	tl := New()
	push := func(method, params string) { t.Helper(); pushWire(t, tl, method, params) }
	const model = `{"run_id":"r1","state":"running","phase":"model"}`
	push("agent.run", model)
	push("agent.tool_start", `{"id":"t1","tool":"readfile"}`)
	push("agent.run", model)
	push("agent.delta", `{"kind":"assistant","content":"new "}`)
	reply := tl.Entries()[1]
	push("agent.tool_end", `{"id":"t1","tool":"readfile","result":"late"}`)
	requireStage(t, tl, StageReplying)
	push("agent.delta", `{"kind":"assistant","content":"reply"}`)
	got := tl.Entries()
	if len(got) != 2 || got[0].ToolStatus != ToolDone || got[1].ID != reply.ID || got[1].Text != "new reply" || !got[1].Streaming {
		t.Fatalf("late result interrupted the new reply: %+v", got)
	}
}

func TestV0323InteractionToolEndOrdering(t *testing.T) {
	// Reply wakes the tool before the daemon emits interaction_resolved; either
	// notification order is possible (service.handleAskReply/handleGuardReply).
	for _, endFirst := range []bool{false, true} {
		name := "resolve_then_end"
		if endFirst {
			name = "end_then_resolve"
		}
		t.Run(name, func(t *testing.T) {
			tl := New()
			push := func(method, params string) { t.Helper(); pushWire(t, tl, method, params) }
			push("agent.run", `{"run_id":"r1","state":"running","phase":"model","can_control":true}`)
			push("agent.tool_start", `{"id":"t1","tool":"ask_user"}`)
			push("agent.ask_user", `{"id":"q1","question":"Continue?","can_reply":true}`)
			requireStage(t, tl, StageAsk)
			end := func() { push("agent.tool_end", `{"id":"t1","tool":"ask_user","result":"yes"}`) }
			if endFirst {
				end()
				requireStage(t, tl, StageAsk)
			}
			push("agent.interaction_resolved", `{"id":"q1"}`)
			if !endFirst {
				requireStage(t, tl, StageTool)
				end()
			}
			if tl.Interaction() != nil {
				t.Fatal("resolved interaction is still pending")
			}
			requireStage(t, tl, StageWaitingAfterTool)
		})
	}
}

func TestV0323ModelCanResumeBeforeInteractionResolved(t *testing.T) {
	tl := New()
	push := func(method, params string) { t.Helper(); pushWire(t, tl, method, params) }
	const model = `{"run_id":"r1","state":"running","phase":"model","can_control":true}`
	push("agent.run", model)
	push("agent.tool_start", `{"id":"t1","tool":"readfile"}`)
	push("agent.guard_confirm", `{"id":"g1","tool":"readfile","tool_call_id":"t1","can_reply":true}`)
	requireStage(t, tl, StageGuard)
	push("agent.tool_end", `{"id":"t1","tool":"readfile","result":"ok"}`)
	push("agent.run", model)
	requireStage(t, tl, StageWaitingModel)
	if tl.Interaction() != nil || !tl.CanSteer() {
		t.Fatal("next model request retained the old interaction")
	}
	push("agent.delta", `{"kind":"assistant","content":"answer"}`)
	push("agent.interaction_resolved", `{"id":"g1"}`)
	requireStage(t, tl, StageReplying)
	if !tl.Entries()[1].Streaming {
		t.Fatal("late resolved event closed the new stream")
	}
}
