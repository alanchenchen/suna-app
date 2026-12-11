package ui

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestComposerFlowStagesChatUntilFirstSend(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, server := connectFake(t)
	prior := prepareComposerChat(t, a, server)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(func(ctx *ui.Context) {
		ui.Column(ctx).Fill().Children(func() {
			ui.Button(ctx, "Return to original chat").OnClick(func() { screen.switchChat(prior) })
			ui.Box(ctx).FillWidth().Grow(1).Children(func() { screen.View(ctx) })
		})
	}, 720, 860)
	if !tester.HasText("prior conversation") {
		t.Fatalf("missing attached conversation: %q", tester.Texts())
	}
	tester.Type("unsent in existing chat")

	// Native menu entry point, without launching the application or menu.
	before := server.Calls()
	screen.NewChat()
	tester.Frame()
	if a.CurrentSessionID() != prior || !slices.Equal(before, server.Calls()) {
		t.Fatalf("staging a new chat changed the attached session or sent RPCs: %v", server.Calls()[len(before):])
	}
	if !tester.HasText(locales.EmptyPrompt()) || !tester.HasText(locales.CwdPick()) || tester.HasText("prior conversation") {
		t.Fatalf("draft did not replace the attached timeline: %q", tester.Texts())
	}
	if got := screen.composer.Draft(); got != "" {
		t.Fatalf("previous chat's unsent text leaked into new chat: %q", got)
	}
	if _, ok := tester.Find(displayCWD(home)); !ok {
		t.Fatalf("draft cwd did not default to home: %q", tester.Texts())
	}

	// Seed the result of the native folder picker; everything after it goes
	// through the real composer. The test never opens a system dialog.
	chosen := filepath.Join(home, "picked-folder")
	screen.newChatCWD = chosen
	tester.Frame()
	if _, ok := tester.Find(displayCWD(chosen)); !ok {
		t.Fatalf("draft did not show its chosen folder: %q", tester.Texts())
	}
	server.FailMethod(protocol.MethodSessionCreate, "cannot create yet")
	tester.Type("first draft message")
	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("cannot create yet") })
	if got := screen.composer.Draft(); got != "first draft message" {
		t.Fatalf("create rejection discarded text: %q", got)
	}
	if a.CurrentSessionID() != prior || len(server.Sessions()) != 1 || len(server.Messages()) != 0 {
		t.Fatalf("create failure changed chat or sent input: id=%q sessions=%v messages=%v", a.CurrentSessionID(), server.Sessions(), server.Messages())
	}

	server.ClearFailures()
	server.FailMethod(protocol.MethodAgentSendMessage, "send rejected")
	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("send rejected") })
	if screen.composer.Draft() != "first draft message" || !tester.HasText(locales.EmptyPrompt()) {
		t.Fatalf("rejected first send lost the local draft: draft=%q view=%q", screen.composer.Draft(), tester.Texts())
	}
	if a.CurrentSessionID() != prior {
		t.Fatalf("prior chat was not restored after a rejected first send: got %q, want %q", a.CurrentSessionID(), prior)
	}

	server.ClearFailures()
	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool {
		return !screen.composer.stagedChat && tester.HasText("first draft message")
	})
	if got := server.Messages(); !slices.Equal(got, []string{"first draft message"}) {
		t.Fatalf("accepted messages = %v", got)
	}
	if got := server.Sessions(); len(got) != 2 || got[1].CWD != chosen || got[1].ID != a.CurrentSessionID() {
		t.Fatalf("expected one new session in the chosen folder, got %v", got)
	}
	if got := screen.composer.Draft(); got != "" {
		t.Fatalf("accepted send did not clear draft: %q", got)
	}

	// Switching back must restore that chat's independent unsent input.
	current := a.CurrentSessionID()
	beforeSwitch := server.Calls()
	server.FailMethod(protocol.MethodSessionAttach, "attach rejected")
	if err := tester.Click(locales.InputPlaceholder()); err != nil {
		t.Fatal(err)
	}
	tester.Type("draft in the new conversation")
	if got := screen.composer.Draft(); got != "draft in the new conversation" {
		t.Fatalf("composer did not accept input before switch: %q", got)
	}
	if err := tester.Click("Return to original chat"); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("attach rejected") })
	if a.CurrentSessionID() != current || !tester.HasText("first draft message") || screen.composer.Draft() != "draft in the new conversation" {
		t.Fatalf("failed switch changed the active chat or its draft: id=%q, draft=%q, view=%v", a.CurrentSessionID(), screen.composer.Draft(), tester.Texts())
	}
	if got := server.Calls()[len(beforeSwitch):]; slices.Contains(got, protocol.MethodSessionDetach) {
		t.Fatalf("failed switch detached the previous chat: %v", got)
	}
	server.ClearFailures()
	if err := tester.Click("Return to original chat"); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return a.CurrentSessionID() == prior && tester.HasText("prior conversation") })
	if got := screen.composer.Draft(); got != "unsent in existing chat" {
		t.Fatalf("previous chat draft = %q", got)
	}
}

func TestComposerFlowSendsImageOnlyAndDedupesByContent(t *testing.T) {
	for _, input := range []string{"click", "enter"} {
		t.Run(input, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			a, server := connectFake(t)
			screen := NewScreen(a, LightTheme())
			tester := ui.NewTester(screen.View, 720, 860)
			first, firstBytes := composerTestPNG(t, "same.png", color.RGBA{R: 100, A: 255})
			second, secondBytes := composerTestPNG(t, "same.png", color.RGBA{B: 100, A: 255})
			if len(firstBytes) != len(secondBytes) || bytes.Equal(firstBytes, secondBytes) {
				t.Fatal("fixtures must have different content but the same size")
			}
			duplicate := filepath.Join(t.TempDir(), "another-name.png")
			if err := os.WriteFile(duplicate, firstBytes, 0o600); err != nil {
				t.Fatal(err)
			}
			button := composerControl(t, tester, locales.ActionSend())
			if !tester.DropFiles(button.X-12, button.Y+button.H/2, first, second, duplicate) {
				t.Fatal("composer did not accept file drop")
			}
			if got := len(screen.composer.Attachments()); got != 2 {
				t.Fatalf("got %d distinct images; want two, despite the same basename and size", got)
			}
			if len(server.Sessions()) != 0 {
				t.Fatal("drop created a session before send")
			}
			send := func() {
				if input == "enter" {
					tester.Key(0, ui.KeyEnter)
					return
				}
				if err := tester.Click(locales.ActionSend()); err != nil {
					t.Fatal(err)
				}
			}
			server.FailMethod(protocol.MethodAgentSendMessage, "images rejected")
			send()
			waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("images rejected") })
			if got := len(screen.composer.Attachments()); got != 2 {
				t.Fatalf("rejected send left %d attachments, want 2", got)
			}
			server.ClearFailures()
			send()
			waitComposerFlow(t, screen, tester, func() bool { return len(server.Messages()) == 1 && !screen.composer.stagedChat })
			if got := server.Messages(); !slices.Equal(got, []string{""}) {
				t.Fatalf("image-only send carried unexpected text: %q", got)
			}
			if got := len(screen.composer.Attachments()); got != 0 || len(server.Sessions()) != 1 {
				t.Fatalf("repeat created another chat or retained sent attachments: sessions=%v, attachments=%d", server.Sessions(), got)
			}
			// 拖拽的图片引用原文件，不复制到附件目录。
			if _, err := os.Stat(first); err != nil {
				t.Fatalf("dropped file should stay in place: %v", err)
			}
			if dir, err := attachmentsDir(a.CurrentSessionID()); err == nil {
				if files, readErr := os.ReadDir(dir); readErr == nil && len(files) > 0 {
					t.Fatalf("dragged images were copied into attachments: %v", files)
				}
			}
			for _, path := range []string{first, second} {
				name := filepath.Base(path)
				if _, ok := tester.AccessByRole(ui.RoleButton, locales.In("en").ImagePreviewOpen(locales.In("en").ImageLabel()+" · "+name)); !ok {
					t.Fatalf("submitted timeline is missing image preview %q: %+v", name, tester.AccessAll())
				}
			}
		})
	}
}

func TestComposerFlowBlocksRunActionsAndRetainsDraft(t *testing.T) {
	for _, tc := range []struct {
		name, state string
		canControl  bool
		interaction bool
	}{
		{name: "observer", state: "running"},
		{name: "cancelling", state: "cancelling", canControl: true},
		{name: "interaction during run", state: "running", canControl: true, interaction: true},
		{name: "interaction without run", interaction: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, server := connectFake(t)
			id := prepareComposerChat(t, a, server)
			screen := NewScreen(a, LightTheme())
			tester := ui.NewTester(screen.View, 720, 860)
			tester.Type("a note that must stay")
			if tc.state != "" {
				pushComposerEvent(t, a, server, protocol.NotifyAgentRun, map[string]any{
					"session_id": id, "run_id": "run-1", "state": tc.state, "can_control": tc.canControl, "phase": "model",
				})
			}
			if tc.interaction {
				pushComposerEvent(t, a, server, protocol.NotifyAgentGuardConfirm, map[string]any{
					"session_id": id, "id": "guard-1", "tool": "readfile", "reason": "approval required", "can_reply": true,
				})
			}
			tester.Frame()
			before := server.Calls()
			tester.Key(0, ui.KeyEnter)
			if tc.interaction {
				// 决策与输入共用一张卡：Guard 不允许输入，就不画输入框与发送按钮；
				// 但停止按钮保留，用户可能不想回答、直接结束本轮。
				for _, label := range []string{locales.ActionSend(), locales.ActionSteer()} {
					if tester.HasText(label) {
						t.Fatalf("blocked composer still offers %q: %q", label, tester.Texts())
					}
				}
				composerClickAt(t, tester, locales.ActionStop())
				// 停止是允许的：用户可能不想回答，直接结束本轮。
				// 这里只要求它不把草稿当成新消息发出去。
				if got := screen.composer.Draft(); got != "a note that must stay" {
					t.Fatalf("stop discarded the draft: %q", got)
				}
				return
			} else if tc.state != "" {
				composerClickAt(t, tester, locales.ActionSteer())
				composerClickAt(t, tester, locales.ActionStop())
			} else {
				composerClickAt(t, tester, locales.ActionSend())
			}
			if screen.composer.busy() || !slices.Equal(before, server.Calls()) {
				t.Fatalf("blocked composer started an RPC: %v", server.Calls()[len(before):])
			}
			if got := screen.composer.Draft(); got != "a note that must stay" {
				t.Fatalf("blocked submission discarded draft: %q", got)
			}
		})
	}
}

func TestComposerFlowSteersAndCancelsOnlyWhenAllowed(t *testing.T) {
	a, server := connectFake(t)
	id := prepareComposerChat(t, a, server)
	pushComposerEvent(t, a, server, protocol.NotifyAgentRun, map[string]any{
		"session_id": id, "run_id": "run-1", "state": "running", "can_control": true, "phase": "model",
	})
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	tester.Type("keep this steering note")
	server.FailMethod(protocol.MethodAgentSteer, "steer rejected")
	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("steer rejected") })
	if got := screen.composer.Draft(); got != "keep this steering note" {
		t.Fatalf("rejected steer discarded text: %q", got)
	}
	server.ClearFailures()
	composerClickAt(t, tester, locales.ActionSteer())
	waitComposerFlow(t, screen, tester, func() bool { return screen.composer.Draft() == "" })
	if got := server.Calls(); composerCallCount(got, protocol.MethodAgentSteer) != 2 || composerCallCount(got, protocol.MethodAgentSendMessage) != 0 {
		t.Fatalf("steering did not use only the steer RPC: %v", got)
	}
	if err := tester.Click(locales.ActionStop()); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return composerCallCount(server.Calls(), protocol.MethodAgentCancel) == 1 })
	// Fake Runtime has not emitted a cancelling event yet. The accepted stop
	// still must not be duplicated in that gap.
	composerClickAt(t, tester, locales.ActionStop())
	if screen.composer.busy() || composerCallCount(server.Calls(), protocol.MethodAgentCancel) != 1 {
		t.Fatalf("second stop issued before the run state event: %v", server.Calls())
	}
}

func prepareComposerChat(t *testing.T, a *app.App, server *fakeruntime.Server) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := a.StartChat(ctx, filepath.Join(t.TempDir(), "original-chat")); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentSessionID()
	server.SetHistory(id, []map[string]any{{"role": "user", "content": "prior conversation", "kind": "text"}})
	pushComposerEvent(t, a, server, protocol.NotifySessionUserMessage, map[string]any{
		"session_id": id, "message_id": "prior", "parts": []map[string]any{{"type": "text", "text": "prior conversation"}},
	})
	return id
}

func pushComposerEvent(t *testing.T, a *app.App, server *fakeruntime.Server, method string, params any) {
	t.Helper()
	changed := make(chan struct{}, 1)
	a.SetOnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	defer a.SetOnChange(nil)
	server.Push(method, params)
	select {
	case <-changed:
	case <-time.After(3 * time.Second):
		t.Fatalf("runtime notification %q was not applied", method)
	}
}

func waitComposerFlow(t *testing.T, screen *Screen, tester *ui.Tester, done func() bool) {
	t.Helper()
	waitFor(t, func() bool {
		tester.Frame()
		return !screen.composer.busy() && done()
	}, "composer action did not settle")
}

func composerControl(t *testing.T, tester *ui.Tester, label string) ui.Rect {
	t.Helper()
	rect, ok := tester.Find(label)
	if !ok {
		t.Fatalf("missing %q in %q", label, tester.Texts())
	}
	return rect
}

func composerClickAt(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	rect := composerControl(t, tester, label)
	tester.ClickAt(rect.X+rect.W/2, rect.Y+rect.H/2)
}

func composerCallCount(calls []string, method string) int {
	n := 0
	for _, call := range calls {
		if call == method {
			n++
		}
	}
	return n
}

func composerTestPNG(t *testing.T, name string, fill color.RGBA) (string, []byte) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, fill)
	var data bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path, data.Bytes()
}
