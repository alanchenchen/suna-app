package ui

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestComposerStatusStages(t *testing.T) {
	cases := []struct {
		name  string
		stage timeline.Stage
		want  string
	}{
		{"preparing", timeline.StageWaitingModel, locales.PhasePreparingReply()},
		{"thinking", timeline.StageReasoning, locales.PhaseThinking()},
		{"replying", timeline.StageReplying, locales.PhaseWritingReply()},
		{"tools", timeline.StageTool, locales.PhaseExecuting()},
		{"after tools", timeline.StageWaitingAfterTool, locales.PhaseAfterTool()},
		{"guard", timeline.StageGuard, locales.ToolGuardWaiting()},
		{"ask", timeline.StageAsk, locales.PhaseWaitingAsk()},
		{"compact", timeline.StageCompact, locales.PhaseCompacting()},
		{"skill", timeline.StageSkill, locales.PhaseLoadingSkill()},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := &timeline.Run{State: protocol.AgentRunRunning, Stage: tc.stage, CanControl: true}
			c := &Composer{}
			tester := ui.NewTesterWith(func(ctx *ui.Context) {
				c.statusLine(ctx, LightTheme(), run, false)
			}, 600, 100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			if !tester.HasText(tc.want) {
				t.Fatalf("missing %q: %q", tc.want, tester.Texts())
			}
			_, spinning := tester.AccessByRole(ui.RoleProgress, tc.want)
			wantSpin := tc.stage != timeline.StageAsk && tc.stage != timeline.StageGuard
			if spinning != wantSpin {
				t.Fatalf("spinner for %q = %v, want %v", tc.want, spinning, wantSpin)
			}
		})
	}
}

func TestComposerStatusRealTimeline(t *testing.T) {
	tl := timeline.New()
	push := func(method string, p any) {
		b, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		if !tl.HandleNotification(protocol.Notification{Method: method, Params: b}) {
			t.Fatal("notification not handled")
		}
	}
	push(protocol.NotifyAgentRun, protocol.AgentRunParams{RunID: "r", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseModel, CanControl: true})
	c := &Composer{}
	tester := ui.NewTesterWith(func(ctx *ui.Context) { c.statusLine(ctx, LightTheme(), tl.Run(), false) }, 600, 120, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	assertStatus := func(want string) {
		t.Helper()
		tester.Frame()
		if !tester.HasText(want) {
			t.Fatalf("missing %q: %q", want, tester.Texts())
		}
		if _, ok := tester.AccessByRole(ui.RoleProgress, want); !ok {
			t.Fatalf("missing spinner for %q", want)
		}
	}
	assertStatus(locales.PhasePreparingReply())
	push(protocol.NotifyAgentDelta, protocol.AgentDeltaParams{RunID: "r", Kind: protocol.AgentDeltaReasoning, Content: "thinking"})
	tl.Flush()
	assertStatus(locales.PhaseThinking())
	push(protocol.NotifyAgentDelta, protocol.AgentDeltaParams{RunID: "r", Kind: protocol.AgentDeltaAssistant, Content: "answer"})
	tl.Flush()
	assertStatus(locales.PhaseWritingReply())
	if len(tl.Entries()) < 2 {
		t.Fatalf("expected synthetic reasoning and reply entries: %+v", tl.Entries())
	}
	push(protocol.NotifyAgentRun, protocol.AgentRunParams{RunID: "r", State: protocol.AgentRunRunning, CanControl: false})
	assertStatus(locales.PhaseWritingReply())
	if tester.HasText(locales.ObservingRun()) {
		t.Fatal("the timeline status duplicates the composer's observer notice")
	}
}

func TestComposerStatusLabelsFallbackAndTerminal(t *testing.T) {
	msg := locales.In("en")
	if got := runStatusLabel(msg, nil); got != "" {
		t.Fatalf("nil run label = %q", got)
	}
	cases := []struct {
		name string
		run  timeline.Run
		want string
	}{
		{"snapshot model", timeline.Run{State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseModel}, locales.PhasePreparingReply()},
		{"unknown stage", timeline.Run{State: protocol.AgentRunRunning}, locales.PhaseRunning()},
		{"elapsed", timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageReasoning, ElapsedMs: 1200}, locales.PhaseThinking() + " · 1.2s"},
		{"retry", timeline.Run{State: protocol.AgentRunRetrying}, locales.RunRetryingShort()},
		{"cancelling", timeline.Run{State: protocol.AgentRunCancelling}, locales.RunCancelling()},
		{"cancelled", timeline.Run{State: protocol.AgentRunCancelled}, locales.RunCancelled()},
		{"done", timeline.Run{State: protocol.AgentRunDone}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := runStatusLabel(msg, &tc.run); got != tc.want {
				t.Fatalf("label = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComposerStatusRetryTerminalAndResume(t *testing.T) {
	run := &timeline.Run{ID: "r", State: protocol.AgentRunRetrying, Attempt: 2, CanControl: true}
	resumed := ""
	tester := ui.NewTesterWith(func(ctx *ui.Context) {
		if run.State == protocol.AgentRunFailed {
			failedRunStatus(ctx, LightTheme(), run, false, false, func() { resumed = run.ID })
			return
		}
		(&Composer{}).statusLine(ctx, LightTheme(), run, false)
	}, 600, 155, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	want := locales.RunRetrying("2")
	if !tester.HasText(want) {
		t.Fatalf("missing retry %q: %q", want, tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleProgress, want); ok {
		t.Fatal("automatic retry should be a quiet status row")
	}
	run.State = protocol.AgentRunFailed
	run.ResumeAvailable = true
	tester.Frame()
	if !tester.HasText(locales.RunFailed()) {
		t.Fatalf("missing failure: %q", tester.Texts())
	}
	if _, ok := tester.AccessByRole(ui.RoleProgress, locales.RunFailed()); ok {
		t.Fatal("failure must not spin")
	}
	if err := tester.Click(locales.ActionResume()); err != nil {
		t.Fatal(err)
	}
	if resumed != "r" {
		t.Fatalf("resume ID = %q", resumed)
	}
	run.State = protocol.AgentRunDone
	tester.Frame()
	if tester.HasText(locales.RunFailed()) || tester.HasText(locales.ActionResume()) {
		t.Fatalf("done retained status: %q", tester.Texts())
	}
}
