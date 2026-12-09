package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestDecisionFlowAskCustomAndOptions(t *testing.T) {
	f := newDecisionFlow(t)
	const question = "Which folder should I use?"
	f.push(protocol.NotifyAgentAskUser, protocol.AskUserParams{
		ID: "mixed", Question: question, Options: []string{"Current folder", "Home folder"}, CanReply: true, AllowCustom: true,
	})
	input := decisionAccess(t, f.tester, ui.RoleTextField, locales.InputPlaceholderAnswer())
	if !input.Focused || input.Description != question {
		t.Fatalf("custom input not focused or missing question: %+v", input)
	}
	for _, option := range []string{"Current folder", "Home folder"} {
		if button := decisionAccess(t, f.tester, ui.RoleButton, option); !button.Focusable || button.Disabled {
			t.Fatalf("option is not actionable: %+v", button)
		}
	}
	f.tester.Key(0, ui.KeyEnter)
	f.tester.Type("   ")
	f.tester.Key(0, ui.KeyEnter)
	if button := decisionAccess(t, f.tester, ui.RoleButton, locales.ActionSend()); !button.Disabled {
		t.Fatalf("whitespace-only answer enabled send: %+v", button)
	}
	f.tester.Type("  another folder  ")
	f.tester.Compose("資料", 2)
	f.tester.Key(0, ui.KeyEnter)
	f.tester.Compose("", 0)
	f.noReply()

	f.server.FailNext(protocol.MethodAgentAskReply, "try the same answer again")
	f.tester.Key(0, ui.KeyEnter)
	f.wantReply(protocol.MethodAgentAskReply, protocol.AskReplyParams{ID: "mixed", Answer: "another folder"})
	f.wait(func() bool { return f.tester.HasText("try the same answer again") })
	if input := decisionAccess(t, f.tester, ui.RoleTextField, locales.InputPlaceholderAnswer()); input.ReadOnly || strings.TrimSpace(input.Value) != "another folder" {
		t.Fatalf("failed reply lost or locked the draft: %+v", input)
	}
	f.click(locales.ActionSend())
	f.wantReply(protocol.MethodAgentAskReply, protocol.AskReplyParams{ID: "mixed", Answer: "another folder"})
	f.wait(func() bool {
		a, ok := f.tester.AccessByRole(ui.RoleGroup, locales.PhaseWaitingAsk())
		return ok && a.Busy
	})
	if !f.tester.HasText(question) || !decisionAccess(t, f.tester, ui.RoleButton, "Current folder").Disabled {
		t.Fatal("reply acknowledgement removed the card or re-enabled duplicate replies")
	}
	f.tester.Key(0, ui.KeyEnter)
	f.noReply()
	f.resolve("mixed")
	if f.tester.HasText(question) {
		t.Fatal("resolved AskUser card is still present")
	}

	f.push(protocol.NotifyAgentAskUser, protocol.AskUserParams{
		ID: "options", Question: "Pick a preset", Options: []string{"Use preset A", "Use preset B"}, CanReply: true,
	})
	if _, ok := f.tester.AccessByRole(ui.RoleTextField, locales.InputPlaceholderAnswer()); ok {
		t.Fatal("options-only AskUser has a free-text field")
	}
	if prompt := decisionAccess(t, f.tester, ui.RoleText, "Pick a preset"); !prompt.Focused {
		t.Fatalf("options-only prompt did not start at a safe focus: %+v", prompt)
	}
	f.tester.Key(0, ui.KeyEnter)
	f.noReply()
	f.tester.Key(0, ui.KeyTab)
	if choice := decisionAccess(t, f.tester, ui.RoleButton, "Use preset A"); !choice.Focused {
		t.Fatalf("Tab did not reach first option: %+v", choice)
	}
	f.tester.Key(0, ui.KeyEnter)
	f.wantReply(protocol.MethodAgentAskReply, protocol.AskReplyParams{ID: "options", Answer: "Use preset A"})
	f.resolve("options")

	f.push(protocol.NotifyAgentAskUser, protocol.AskUserParams{
		ID: "custom-only", Question: "Write a short answer", CanReply: true, AllowCustom: true,
	})
	if input := decisionAccess(t, f.tester, ui.RoleTextField, locales.InputPlaceholderAnswer()); !input.Focused || input.Value != "" {
		t.Fatalf("new custom-only question did not get a fresh focused input: %+v", input)
	}
	f.tester.Type("fresh answer")
	f.tester.Key(0, ui.KeyEnter)
	f.wantReply(protocol.MethodAgentAskReply, protocol.AskReplyParams{ID: "custom-only", Answer: "fresh answer"})
}

func TestDecisionFlowObserverHandoff(t *testing.T) {
	f := newDecisionFlow(t)
	f.tester.Type("ordinary chat draft")
	f.push(protocol.NotifyAgentRun, protocol.AgentRunParams{
		SessionID: f.id, RunID: "run-1", State: protocol.AgentRunRunning, Phase: protocol.AgentRunPhaseAsk, CanControl: false,
	})
	ask := protocol.AskUserParams{
		ID: "handoff", Question: "Choose how to continue", Options: []string{"Continue as planned"}, AllowCustom: true,
	}
	f.push(protocol.NotifyAgentAskUser, ask)
	for _, text := range []string{ask.Question, ask.Options[0], locales.ObservingRun()} {
		if !f.tester.HasText(text) {
			t.Fatalf("observer cannot see %q: %q", text, f.tester.Texts())
		}
	}
	if _, ok := f.tester.AccessByRole(ui.RoleButton, ask.Options[0]); ok {
		t.Fatal("observer can access an option button")
	}
	if _, ok := f.tester.AccessByRole(ui.RoleTextField, locales.InputPlaceholderAnswer()); ok {
		t.Fatal("observer can access a reply field")
	}
	before := f.server.Calls()
	f.tester.Key(0, ui.KeyEnter)
	if f.screen.composer.busy() || !slices.Equal(before, f.server.Calls()) || f.screen.composer.Draft() != "ordinary chat draft" {
		t.Fatal("observer Enter sent a message or discarded the composer draft")
	}
	f.noReply()
	ask.CanReply = true // Handoff can arrive before a run can_control update.
	f.push(protocol.NotifyAgentAskUser, ask)
	if f.tester.HasText(locales.ObservingRun()) || !decisionAccess(t, f.tester, ui.RoleTextField, locales.InputPlaceholderAnswer()).Focused {
		t.Fatal("handoff did not activate and focus the reply controls")
	}
	// Options are still reachable by keyboard, and a redraw must not steal focus back.
	f.tester.Key(ui.Shift, ui.KeyTab)
	f.tester.Frame()
	if choice := decisionAccess(t, f.tester, ui.RoleButton, ask.Options[0]); !choice.Focused {
		t.Fatalf("card stole focus back from the option: %+v", choice)
	}
	f.tester.Key(0, ui.KeySpace)
	f.wantReply(protocol.MethodAgentAskReply, protocol.AskReplyParams{ID: "handoff", Answer: ask.Options[0]})
	if draft := f.screen.composer.Draft(); draft != "ordinary chat draft" {
		t.Fatalf("reply overwrote the independent composer draft: %q", draft)
	}
}

func TestDecisionFlowGuardPublicDecisions(t *testing.T) {
	f := newDecisionFlow(t)
	guard := protocol.GuardConfirmParams{
		ID: "guard-reject", Tool: "update_file", Params: map[string]any{"path": "example.txt"},
		Reason: "This will edit a file", ReviewMessage: "Review the target first",
	}
	f.push(protocol.NotifyAgentGuardConfirm, guard)
	for _, text := range []string{guard.Tool, guard.Reason, "example.txt", guard.ReviewMessage, locales.ObservingRun()} {
		if !f.tester.HasText(text) {
			t.Fatalf("observer cannot review %q: %q", text, f.tester.Texts())
		}
	}
	for _, label := range []string{locales.ActionAllow(), locales.ActionReject()} {
		if _, ok := f.tester.AccessByRole(ui.RoleButton, label); ok {
			t.Fatalf("observer can access %q", label)
		}
	}
	guard.CanReply = true
	f.push(protocol.NotifyAgentGuardConfirm, guard)
	if title := decisionAccess(t, f.tester, ui.RoleHeading, locales.GuardTitle()); !title.Focused || !slices.Contains(title.DescribedBy, guard.Tool) {
		t.Fatalf("guard title has no safe focus or tool context: %+v", title)
	}
	f.tester.Key(0, ui.KeyEnter)
	f.tester.Key(0, ui.KeyEscape)
	f.noReply()
	// "confirm" is a tool_guard notification value, never a reply.
	shown := f.app.Timeline().Interaction()
	if pending := f.screen.reply(shown, "confirm", ""); pending != nil {
		t.Fatal("undocumented guard reply was scheduled")
	}
	for range 4 {
		f.tester.Key(0, ui.KeyTab)
		if decisionAccess(t, f.tester, ui.RoleButton, locales.ActionReject()).Focused {
			break
		}
	}
	if reject := decisionAccess(t, f.tester, ui.RoleButton, locales.ActionReject()); !reject.Focused {
		t.Fatalf("Tab did not reach Reject: %+v", reject)
	}
	before := len(f.server.Calls())
	f.tester.Key(0, ui.KeySpace)
	f.wantReply(protocol.MethodAgentGuardReply, protocol.GuardReplyParams{ID: guard.ID, Decision: "reject"})
	f.resolve(guard.ID)
	guard.ID = "guard-approve"
	f.push(protocol.NotifyAgentGuardConfirm, guard)
	if pending := f.screen.reply(shown, "approve", ""); pending != nil {
		t.Fatal("reply using a stale card was scheduled")
	}
	f.click(locales.ActionAllow())
	f.wantReply(protocol.MethodAgentGuardReply, protocol.GuardReplyParams{ID: guard.ID, Decision: "approve"})
	f.resolve(guard.ID)
	if got := f.server.Calls()[before:]; !slices.Equal(got, []string{protocol.MethodAgentGuardReply, protocol.MethodAgentGuardReply}) {
		t.Fatalf("guard actions also sent another command: %v", got)
	}
}

func TestDecisionReasoningDisclosure(t *testing.T) {
	f := newDecisionFlow(t)
	f.push(protocol.NotifyAgentDelta, protocol.AgentDeltaParams{RunID: "thought", Kind: "reasoning", Content: "Private summary for this test"})
	f.push(protocol.NotifyAgentRun, protocol.AgentRunParams{RunID: "thought", State: protocol.AgentRunDone})
	const detail = "Private summary for this test"
	entries := f.app.Timeline().Entries()
	index := slices.IndexFunc(entries, func(e *timeline.Entry) bool { return e.Kind == timeline.KindReasoning })
	if index < 0 {
		t.Fatal("fake Runtime reasoning did not reach the timeline")
	}
	label := reasoningHeading(locales.In("en"), entries[index], time.Time{}).label()
	if disclosure := decisionAccess(t, f.tester, ui.RoleDisclosure, label); !disclosure.Focusable || disclosure.Expanded || f.tester.HasText(detail) {
		t.Fatalf("reasoning does not start collapsed: %+v", disclosure)
	}
	for range 16 {
		f.tester.Key(0, ui.KeyTab)
		if decisionAccess(t, f.tester, ui.RoleDisclosure, label).Focused {
			break
		}
	}
	if !decisionAccess(t, f.tester, ui.RoleDisclosure, label).Focused {
		t.Fatal("reasoning disclosure is not reachable by Tab")
	}
	f.tester.Key(0, ui.KeyEnter)
	if disclosure := decisionAccess(t, f.tester, ui.RoleDisclosure, label); !disclosure.Expanded || !f.tester.HasText(detail) {
		t.Fatalf("Enter did not expose the reasoning and its expanded state: %+v; texts: %q", disclosure, f.tester.Texts())
	}
	f.tester.Key(0, ui.KeySpace)
	if decisionAccess(t, f.tester, ui.RoleDisclosure, label).Expanded || f.tester.HasText(detail) {
		t.Fatal("Space did not collapse reasoning")
	}
}

func decisionAccess(t *testing.T, tester *ui.Tester, role ui.Role, name string) ui.AccessInfo {
	t.Helper()
	info, ok := tester.AccessByRole(role, name)
	if !ok {
		t.Fatalf("missing accessible %q (role %v): %q", name, role, tester.Texts())
	}
	return info
}

type decisionFlow struct {
	t       *testing.T
	app     *app.App
	server  *fakeruntime.Server
	screen  *Screen
	tester  *ui.Tester
	id      string
	replies <-chan decisionRPC
}

func newDecisionFlow(t *testing.T) *decisionFlow {
	t.Helper()
	server := fakeruntime.New(t)
	endpoint, replies := recordDecisionRPCs(t, server.Endpoint())
	a := app.New()
	a.SetEndpointForTest(endpoint)
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	id := prepareComposerChat(t, a, server)
	screen := NewScreen(a, LightTheme())
	return &decisionFlow{t, a, server, screen, ui.NewTester(screen.View, 720, 860), id, replies}
}

func (f *decisionFlow) push(method string, params any) {
	f.t.Helper()
	tl := f.app.Timeline()
	previous := tl.Interaction()
	f.server.Push(method, params)
	// RPC completion may notify the UI just before this event. Wait for the
	// event itself instead of assuming the next App change belongs to it.
	waitFor(f.t, func() bool {
		cur := tl.Interaction()
		switch p := params.(type) {
		case protocol.AskUserParams:
			return cur != nil && cur != previous && cur.ID == p.ID && cur.CanReply == p.CanReply
		case protocol.GuardConfirmParams:
			return cur != nil && cur != previous && cur.ID == p.ID && cur.CanReply == p.CanReply
		case protocol.InteractionResolvedParams:
			return cur == nil || cur.ID != p.ID
		case protocol.AgentRunParams:
			run := tl.Run()
			return run != nil && run.ID == p.RunID && run.State == p.State
		case protocol.AgentDeltaParams:
			return slices.ContainsFunc(tl.Entries(), func(entry *timeline.Entry) bool { return entry.Text == p.Content })
		}
		return false
	}, "fake Runtime event not applied: "+method)
	f.tester.Frame()
}

func (f *decisionFlow) resolve(id string) {
	f.t.Helper()
	f.push(protocol.NotifyAgentInteractionResolved, protocol.InteractionResolvedParams{ID: id, SessionID: f.id})
}

func (f *decisionFlow) click(label string) {
	f.t.Helper()
	if err := f.tester.Click(label); err != nil {
		f.t.Fatal(err)
	}
}

func (f *decisionFlow) wait(done func() bool) {
	f.t.Helper()
	waitFor(f.t, func() bool {
		f.tester.Frame()
		return done()
	}, "decision card did not update")
}

func (f *decisionFlow) wantReply(method string, params any) {
	f.t.Helper()
	want, err := json.Marshal(params)
	if err != nil {
		f.t.Fatal(err)
	}
	select {
	case got := <-f.replies:
		if got.Method != method || string(got.Params) != string(want) {
			f.t.Fatalf("reply = %s %s, want %s %s", got.Method, got.Params, method, want)
		}
	case <-time.After(3 * time.Second):
		f.t.Fatalf("no %s request in %v", method, f.server.Calls())
	}
}

func (f *decisionFlow) noReply() {
	f.t.Helper()
	select {
	case got := <-f.replies:
		f.t.Fatalf("unexpected %s %s", got.Method, got.Params)
	default:
	}
}

type decisionRPC struct {
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// 在测试内转发真实 NDJSON，捕获回复参数；共享 fake Runtime 不需要为此改动。
func recordDecisionRPCs(t *testing.T, upstream string) (string, <-chan decisionRPC) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	replies := make(chan decisionRPC, 16)
	stop := make(chan struct{})
	done := make(chan struct{})
	t.Cleanup(func() {
		close(stop)
		_ = listener.Close()
		<-done
	})
	go func() {
		defer close(done)
		client, err := listener.Accept()
		if err != nil {
			return
		}
		defer client.Close()
		server, err := net.DialTimeout("tcp", upstream, time.Second)
		if err != nil {
			return
		}
		defer server.Close()
		readDone := make(chan struct{})
		go func() {
			defer close(readDone)
			_, _ = io.Copy(client, server)
		}()
		defer func() {
			_ = server.Close()
			_ = client.Close()
			<-readDone
		}()
		scanner := bufio.NewScanner(client)
		for scanner.Scan() {
			line := scanner.Bytes()
			var call decisionRPC
			if err := json.Unmarshal(line, &call); err == nil &&
				(call.Method == protocol.MethodAgentAskReply || call.Method == protocol.MethodAgentGuardReply) {
				select {
				case replies <- call:
				case <-stop:
					return
				}
			}
			if _, err := server.Write(append(line, '\n')); err != nil {
				return
			}
		}
	}()
	return listener.Addr().String(), replies
}
