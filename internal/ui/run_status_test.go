package ui

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestRetryStatusCountsOnlyObservedDelay(t *testing.T) {
	msg := locales.In("en")
	run := &timeline.Run{
		State: protocol.AgentRunRetrying, Attempt: 2, DelayMs: 2350, ElapsedMs: 40000, BudgetMs: 120000,
		Error: &protocol.ModelError{Kind: protocol.ModelErrorHTTP, StatusCode: 429, Message: "example-provider <API_KEY>"},
	}
	now := time.Now()
	if label, tick := retryCountdown(msg, run, now); label != "" || tick != 0 {
		t.Fatalf("retry without receipt = %q after %v", label, tick)
	}
	run.RetryReceivedAt = now
	for _, tc := range []struct {
		elapsed time.Duration
		seconds string
		tick    time.Duration
	}{
		{0, "3", 350 * time.Millisecond},
		{350 * time.Millisecond, "2", time.Second},
		{1530 * time.Millisecond, "1", 820 * time.Millisecond},
		{2350 * time.Millisecond, "", 0},
		{3 * time.Second, "", 0},
		{-time.Millisecond, "", 0},
	} {
		label, tick := retryCountdown(msg, run, now.Add(tc.elapsed))
		want := ""
		if tc.seconds != "" {
			want = msg.RunRetryCountdown(tc.seconds)
		}
		if label != want || tick != tc.tick {
			t.Errorf("at %v: %q after %v; want %q after %v", tc.elapsed, label, tick, want, tc.tick)
		}
	}
	// An opaque provider message is not evidence of a connection failure.
	run.Error = &protocol.ModelError{Kind: "new-kind", Message: "connection failed: <API_KEY>"}
	if got := modelDiagnostic(msg, run.Error); got != "" {
		t.Fatalf("unknown error got a made-up reason: %q", got)
	}
}

func TestRetryStatusRefreshesCountdownWithoutEvents(t *testing.T) {
	msg := locales.In("en")
	run := &timeline.Run{State: protocol.AgentRunRetrying, DelayMs: 2200,
		Error: &protocol.ModelError{Kind: protocol.ModelErrorHTTP, StatusCode: 429}}
	c := &Composer{}
	tt := ui.NewTesterWith(func(ctx *ui.Context) {
		c.statusLine(ctx, LightTheme(), run, false)
	}, 600, 100, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetLocale("en")
	run.RetryReceivedAt = tt.Now()
	tt.Frame()
	prefix := msg.RunRetryingShort()
	assert := func(want string) {
		t.Helper()
		if !tt.HasText(want) {
			t.Fatalf("missing %q: %q", want, tt.Texts())
		}
	}
	title := decisionAccess(t, tt, ui.RoleStatus, prefix).Bounds
	countdown := decisionAccess(t, tt, ui.RoleText, msg.RunRetryCountdown("3")).Bounds
	reason := decisionAccess(t, tt, ui.RoleText, modelDiagnostic(msg, run.Error)).Bounds
	if title.Y >= countdown.Y+countdown.H || countdown.Y >= title.Y+title.H || reason.Y < title.Y+title.H {
		t.Fatalf("retry layout: title=%+v countdown=%+v reason=%+v", title, countdown, reason)
	}
	tt.Advance(200 * time.Millisecond)
	assert(msg.RunRetryCountdown("2"))
	tt.Advance(2 * time.Second)
	assert(prefix)
	if tt.HasText(msg.RunRetryCountdown("1")) || tt.HasText(msg.RunRetryCountdown("0")) {
		t.Fatalf("expired countdown remained visible: %q", tt.Texts())
	}
}

func TestFailureShowsReasonAndProviderDetail(t *testing.T) {
	msg := locales.In("en")
	run := &timeline.Run{
		State: protocol.AgentRunFailed,
		Error: &protocol.ModelError{Kind: protocol.ModelErrorHTTP, StatusCode: 401,
			Message: "Incorrect API key provided: sk-example"},
	}
	tt := ui.NewTester(func(c *ui.Context) { failedRunStatus(c, LightTheme(), run, false, false, nil) }, 620, 200)
	tt.SetLocale("en")
	// 分类文案给下一步，provider 原文给具体原因，两者都要在。
	if !tt.HasText(msg.RunFailureCheckCredentials()) || !tt.HasText(msg.RunReasonAuth()+" ("+msg.RunReasonHTTP("401")+")") {
		t.Fatalf("missing classified reason: %q", tt.Texts())
	}
	if !tt.HasText("Incorrect API key provided: sk-example") {
		t.Fatalf("missing provider detail: %q", tt.Texts())
	}
}

// 长原文默认只占两行，展开后才看全文。
func TestFailureDetailCollapsesLongProviderMessage(t *testing.T) {
	msg := locales.In("en")
	long := strings.Repeat("upstream said this request was malformed. ", 12)
	run := &timeline.Run{State: protocol.AgentRunFailed,
		Error: &protocol.ModelError{Kind: protocol.ModelErrorHTTP, StatusCode: 400, Message: long}}
	tt := ui.NewTester(func(c *ui.Context) { failedRunStatus(c, LightTheme(), run, false, false, nil) }, 620, 240)
	tt.SetLocale("en")
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.HasText(msg.ActionExpandError()) {
		t.Fatalf("no expand control for a long message: %q", tt.Texts())
	}
	if err := tt.Click(msg.ActionExpandError()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.HasText(msg.ActionCollapseError()) {
		t.Fatalf("no collapse control after expanding: %q", tt.Texts())
	}
}

func TestRunFailureLayoutKeepsContinueBesideHeadline(t *testing.T) {
	const width = 268 // 主窗最窄时，侧栏打开后的聊天内容宽度。
	for _, lang := range []string{"en", "zh-Hans"} {
		t.Run(lang, func(t *testing.T) {
			msg := locales.In(lang)
			run := &timeline.Run{State: protocol.AgentRunFailed, ResumeAvailable: true,
				Error: &protocol.ModelError{Kind: protocol.ModelErrorNetwork}}
			pending, blocked := false, true
			clicks := 0
			tt := ui.NewTester(func(c *ui.Context) {
				failedRunStatus(c, DarkTheme(), run, blocked, pending, func() { clicks++ })
			}, width, 180)
			tt.SetLocale(lang)
			title := decisionAccess(t, tt, ui.RoleText, msg.RunFailureCheckConnection()).Bounds
			button := decisionAccess(t, tt, ui.RoleButton, msg.ActionResume())
			reason := decisionAccess(t, tt, ui.RoleText, msg.RunReasonNetwork()).Bounds
			hint := decisionAccess(t, tt, ui.RoleText, msg.RunResumeHint()).Bounds
			if !button.Disabled || button.Offscreen || button.Bounds.X+button.Bounds.W > width ||
				button.Bounds.X <= title.X || title.Y >= button.Bounds.Y+button.Bounds.H ||
				button.Bounds.Y >= title.Y+title.H || reason.Y < max(title.Y+title.H, button.Bounds.Y+button.Bounds.H) || hint.Y <= reason.Y {
				t.Fatalf("failure layout: title=%+v button=%+v reason=%+v hint=%+v", title, button, reason, hint)
			}
			tt.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
			if clicks != 0 {
				t.Fatal("disabled Continue dispatched an action")
			}
			blocked = false
			tt.Frame()
			workspaceClick(t, tt, msg.ActionResume())
			if clicks != 1 {
				t.Fatalf("Continue dispatched %d actions", clicks)
			}
			pending = true
			tt.Frame()
			decisionAccess(t, tt, ui.RoleStatus, msg.RunResumePending())
			if tt.HasText(msg.ActionResume()) || tt.HasText(msg.RunFailureCheckConnection()) {
				t.Fatal("resuming still shows the previous failure or action")
			}
		})
	}
}

func TestContinueThisTurnWaitsForNewRun(t *testing.T) {
	a, server := connectFake(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, "/example/project"); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentSessionID()
	server.Push(protocol.NotifyAgentRun, protocol.AgentRunParams{
		SessionID: id, RunID: "failed-run", State: protocol.AgentRunFailed, ResumeAvailable: true,
	})
	waitFor(t, func() bool { return a.Timeline().Run() != nil }, "missing failed run")
	s := NewScreen(a, LightTheme())
	tt := ui.NewTester(func(c *ui.Context) {
		s.composer.finishAction()
		if tail := s.liveTail(LightTheme()); tail != nil {
			tail(c)
		}
	}, 630, 160)
	tt.SetLocale("en")
	msg := locales.In("en")
	if !tt.HasText(msg.ActionResume()) || !tt.HasText(msg.RunResumeHint()) {
		t.Fatalf("missing Continue or no-resend explanation: %q", tt.Texts())
	}
	fail := a.Timeline().Run()
	if err := tt.Click(msg.ActionResume()); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return slices.Contains(server.Calls(), protocol.MethodAgentResumeRun) }, "resume request not received")
	waitFor(t, func() bool {
		tt.Frame()
		return !s.composer.busy()
	}, "resume RPC did not finish")
	if !a.Control().ResumePending(fail) || !tt.HasText(msg.RunResumePending()) || tt.HasText(msg.ActionResume()) {
		t.Fatalf("ACK released Continue before the run arrived: %q", tt.Texts())
	}
	s.resumeRun(fail.ID)
	if s.composer.busy() {
		t.Fatal("duplicate resume was dispatched")
	}
	if len(server.Messages()) != 0 || slices.Contains(server.Calls(), protocol.MethodAgentSendMessage) {
		t.Fatal("resume resent a user message")
	}
	server.Push(protocol.NotifyAgentRun, protocol.AgentRunParams{
		SessionID: id, RunID: "new-run", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseModel,
	})
	waitFor(t, func() bool { return a.Timeline().Run().ID == "new-run" }, "missing subsequent run")
	tt.Frame()
	if a.Control().ResumePending(fail) || tt.HasText(msg.RunResumePending()) {
		t.Fatal("new lifecycle did not clear resume pending")
	}
	s.resumeRun(fail.ID)
	if s.composer.busy() {
		t.Fatal("stale resume was dispatched")
	}
}
