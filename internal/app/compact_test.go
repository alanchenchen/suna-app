package app

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

func TestCompactDoesNotTargetNewAttachment(t *testing.T) {
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if _, err := a.Compact(ctx); err == nil {
		t.Fatal("compact without attachment succeeded")
	}
	if err := a.StartChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}

	// 切换持有 gate；Compact 取旧目标后必须等切换完成，再核对目标。
	switchCtx, release, err := a.lockOperation(ctx)
	if err != nil {
		t.Fatal(err)
	}
	waiting := &compactWaitingContext{Context: ctx, observed: make(chan struct{})}
	done := make(chan error, 1)
	go func() { _, err := a.Compact(waiting); done <- err }()
	select {
	case <-waiting.observed:
	case <-ctx.Done():
		release()
		t.Fatal("compact did not attempt to enter the operation gate")
	}
	// 在 gate 内执行与新会话切换相同的 create + attach，再放行 Compact。
	sessions, tl, err := a.chatState()
	if err == nil {
		var snapshot *protocol.SessionSnapshot
		snapshot, err = sessions.Create(switchCtx, t.TempDir(), "next session")
		if err == nil {
			loadSnapshot(tl, snapshot)
		}
	}
	release()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
	case <-ctx.Done():
		t.Fatal("compact did not complete after session switch")
	}
	if err == nil || !strings.Contains(err.Error(), "attachment changed") || slices.Contains(server.Calls(), protocol.MethodSessionCompact) {
		t.Fatalf("compact bypassed the gate or targeted the wrong attachment: err=%v calls=%v", err, server.Calls())
	}
	if id, err := a.Compact(ctx); err != nil || id != "compact-1" {
		t.Fatalf("compact admission = %q, %v", id, err)
	}
}

// Done 首次被 operation gate 的派生 context 读取时，让测试确认 Compact 已开始等待。
type compactWaitingContext struct {
	context.Context
	observed chan struct{}
	once     sync.Once
}

func (c *compactWaitingContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.observed) })
	return c.Context.Done()
}

func TestCompactAppliedKeepsWireEventsFromConcurrentRun(t *testing.T) {
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	sid := a.CurrentSessionID()
	const newRun = "new-run"
	pushRun := func(id string, state protocol.AgentRunState) {
		server.Push(protocol.NotifyAgentRun, protocol.AgentRunParams{SessionID: sid, RunID: id, State: state})
	}
	pushUser := func(run, msg, text string) {
		server.Push(protocol.NotifySessionUserMessage, protocol.UserMessageParams{
			SessionID: sid, RunID: run, MessageID: msg, Parts: []protocol.MessagePart{{Type: "text", Text: text}},
		})
	}
	pushDelta := func(run, text string) {
		server.Push(protocol.NotifyAgentDelta, protocol.AgentDeltaParams{
			SessionID: sid, RunID: run, Kind: protocol.AgentDeltaAssistant, Content: text,
		})
	}
	pushUser("old-run", "old-user", "original history")
	pushRun("old-run", protocol.AgentRunRunning)
	pushDelta("old-run", "old reply")

	// Runtime 的权威投影已经改写。applied 后 run A 结束，另一个客户端立即
	// 开始 run B；不要把一个可能过时的 attach 快照装到 B 的事件上。
	server.SetHistory(sid, []map[string]any{{"role": "user", "content": "compacted projection", "kind": "text"}})
	before := len(server.Calls())
	server.Push(protocol.NotifySessionCompactState, protocol.CompactState{
		SessionID: sid, CompactID: "c1", Kind: protocol.CompactKindHistory, State: "applied",
	})
	pushRun("old-run", protocol.AgentRunDone)
	pushUser(newRun, "new-user", "new question from the TUI")
	pushRun(newRun, protocol.AgentRunRunning)
	pushDelta(newRun, "part one; ")
	pushDelta(newRun, "part two")
	server.Push(protocol.NotifyAgentAskUser, protocol.AskUserParams{SessionID: sid, ID: "ask-new", Question: "Continue?"})

	// 仅在测试中用同步的假服务器响应作读循环检查点：以上通知已经写到此
	// socket。真实 Runtime 的 RPC 响应不保证排在任意在途通知之后。
	if _, err := a.DaemonStatus(ctx); err != nil {
		t.Fatal(err)
	}
	tl := a.Timeline()
	if got := tl.Compact(); got == nil || got.State != "applied" {
		t.Fatalf("compact state = %+v, want applied", got)
	}
	var text []string
	var compactRows int
	for _, row := range tl.Entries() {
		if row.Kind == timeline.KindCompact {
			compactRows++
			continue
		}
		if row.Kind != timeline.KindTurnDuration {
			text = append(text, row.Text)
		}
	}
	if compactRows != 1 {
		t.Fatalf("compact rows = %d, want 1", compactRows)
	}
	if want := []string{"original history", "old reply", "new question from the TUI", "part one; part two"}; !slices.Equal(text, want) {
		t.Fatalf("timeline lost or duplicated events: got %q, want %q", text, want)
	}
	if run, ask := tl.Run(), tl.Interaction(); !run.Active() || run.ID != newRun || ask == nil || ask.ID != "ask-new" {
		t.Fatalf("live run or decision lost: run=%+v ask=%+v", run, ask)
	}
	if got := server.Calls()[before:]; !slices.Equal(got, []string{protocol.MethodDaemonStatus}) {
		t.Fatalf("compaction triggered unexpected RPCs: %v", got)
	}
}
