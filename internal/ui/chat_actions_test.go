package ui

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func countChatCalls(calls []string, method string) int {
	return len(slices.DeleteFunc(calls, func(call string) bool { return call != method }))
}

func finishChatAction(t *testing.T, s *Screen) {
	t.Helper()
	select {
	case apply := <-s.composer.action:
		s.composer.action = nil
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("chat action did not finish")
	}
}

func TestChatToolbarLivesBelowComposer(t *testing.T) {
	a, server := connectFake(t)
	a.SetConfigForTest(&protocol.ConfigParams{
		Models:      []protocol.ConfigModel{{Provider: "example-provider", Model: "example-model"}},
		ActiveModel: "example-provider/example-model",
	})
	s := NewScreen(a, LightTheme())
	for _, lang := range []string{LangEnglish, LangChinese} {
		tester := myui.NewTester(s.View, 520, 620)
		tester.SetLocale(lang)
		msg := locales.In(lang)
		if tester.HasText(msg.ActionCompact()) || tester.HasText(msg.ActionClearCurrent()) {
			t.Fatal("draft offers actions that require an existing chat")
		}
		input, ok := tester.Find(msg.InputPlaceholder())
		model, modelOK := tester.Find("example-model")
		if !ok || !modelOK || model.Y < input.Y+input.H || model.X < 0 || model.X+model.W > 520 {
			t.Fatalf("model picker is not below the draft input: input=%+v model=%+v", input, model)
		}
	}
	if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{LangEnglish, LangChinese} {
		tester := myui.NewTester(s.View, 520, 620)
		tester.SetLocale(lang)
		msg := locales.In(lang)
		input, ok := tester.Find(msg.InputPlaceholder())
		if !ok {
			t.Fatalf("missing input in %q", tester.Texts())
		}
		if tester.HasText(msg.ActionCompactManually()) || tester.HasText(msg.ActionClearCurrent()) {
			t.Fatal("low-frequency actions should not appear before opening a panel")
		}
		for _, label := range []string{msg.UsageContext(), msg.ActionChatMore()} {
			r, found := tester.Find(label)
			if !found || r.Y < input.Y+input.H || r.X < 0 || r.X+r.W > 520 {
				t.Fatalf("%q not below input or clipped: %+v (input %+v)", label, r, input)
			}
			tester.Move(r.X+r.W/2, r.Y+r.H/2)
			if tester.Cursor() != myui.CursorPointer {
				t.Fatalf("%q has no hand cursor", label)
			}
		}
	}
	if countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 || countChatCalls(server.Calls(), protocol.MethodSessionCompact) != 0 {
		t.Fatal("hover triggered an action")
	}
}

func TestChatClearConfirmationAndDraft(t *testing.T) {
	a, server := connectFake(t)
	ctx := context.Background()
	if err := a.StartChat(ctx, "/example/project"); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	tester := myui.NewTester(s.View, 720, 860)
	workspaceText(t, tester, locales.ActionChatMore())
	id := a.CurrentSessionID()
	s.composer.draft = "unsent"
	s.ClearChat() // menu path
	if !s.chatConfirmationValid() || countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 {
		t.Fatal("menu did not request confirmation")
	}
	tester.Frame()
	workspaceText(t, tester, s.chatConfirm.label)
	workspaceClick(t, tester, locales.ActionCancel())
	if a.CurrentSessionID() != id || s.composer.draft != "unsent" || countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 {
		t.Fatal("cancel changed chat")
	}
	s.clearChat()
	tester.Frame()
	tester.Key(0, myui.KeyEscape)
	if countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 {
		t.Fatal("escape deleted chat")
	}
	workspaceClick(t, tester, locales.ActionChatMore())
	chooseWizardMenuItem(t, tester, locales.ActionClearCurrent())
	if !s.chatConfirmationValid() {
		t.Fatal("confirmation missing")
	}
	workspaceText(t, tester, locales.ChatClearConfirm())
	before := len(server.Calls())
	workspaceClick(t, tester, locales.ChatConfirmClear())
	waitComposerFlow(t, s, tester, func() bool { return a.CurrentSessionID() == "" })
	if a.CurrentSessionID() != "" || s.composer.draft != "" || !s.composer.stagedChat || s.newChatCWD != "/example/project" {
		t.Fatal("confirmed clear did not open a fresh draft in the same folder")
	}
	if got := server.Calls()[before:]; !slices.Equal(got, []string{protocol.MethodSessionDetach, protocol.MethodSessionDelete}) {
		t.Fatalf("clear made unexpected calls: %v", got)
	}
}

func TestClearChatKeepsFolderAndModelUntilFirstSend(t *testing.T) {
	folder := t.TempDir()
	original := sessionModelSnapshot("old-chat", modelOtherRef)
	original.Session.CWD, original.Session.Title = folder, "Old chat title"
	original.Messages = []protocol.SnapshotMessage{{Role: "assistant", Content: "Old chat history"}}
	next := sessionModelSnapshot("new-chat", modelDefaultRef)
	next.Session.CWD, next.Session.Title = folder, ""
	attached := false
	cleared := false
	a, requests, _ := sessionModelRuntime(t, true, func(_ *json.Encoder, req sessionModelRequest) (any, string) {
		switch req.Method {
		case protocol.MethodSessionAttach:
			var p protocol.SessionAttachParams
			if json.Unmarshal(req.Params, &p) == nil && p.SessionID == original.Session.ID && !cleared {
				attached = true
				return original, ""
			}
		case protocol.MethodSessionDetach:
			var p protocol.SessionDetachParams
			if json.Unmarshal(req.Params, &p) == nil && attached && p.SessionID == original.Session.ID {
				attached = false
				return map[string]any{}, ""
			}
		case protocol.MethodSessionDelete:
			var p protocol.SessionDeleteParams
			if json.Unmarshal(req.Params, &p) == nil && !attached && p.SessionID == original.Session.ID {
				cleared = true
				return protocol.SessionDeleteResult{Deleted: true}, ""
			}
		case protocol.MethodSessionCreate:
			var p protocol.SessionCreateParams
			if json.Unmarshal(req.Params, &p) == nil && cleared && p.CWD == folder && p.Title == "" {
				return next, ""
			}
		case protocol.MethodSessionUpdate:
			p := decodeSessionModelUpdate(req)
			if p.SessionID == next.Session.ID {
				if p.ModelRef != nil && *p.ModelRef == modelOtherRef && p.Title == nil {
					next.Session.ModelRef = *p.ModelRef
					return next, ""
				}
				if p.Title != nil && p.ModelRef == nil {
					return next, ""
				}
			}
		case protocol.MethodAgentSendMessage:
			if next.Session.ModelRef == modelOtherRef {
				return map[string]any{}, ""
			}
		}
		return nil, "unexpected clear-chat RPC"
	})
	if err := a.SwitchChat(t.Context(), original.Session.ID); err != nil {
		t.Fatal(err)
	}
	readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
	s := NewScreen(a, LightTheme())
	tester := myui.NewTester(s.View, 720, 860)
	tester.SetLocale("en")
	msg := locales.In("en")

	s.NewChat()
	tester.Frame()
	if s.newChatCWD != "" || !tester.HasText(shortModelRef(modelDefaultRef)) || a.CurrentSessionID() != original.Session.ID {
		t.Fatal("ordinary new chat did not keep the previous attachment and use the defaults")
	}
	noSessionModelRequest(t, requests)
	s.switchChat(original.Session.ID)
	tester.Frame()

	workspaceClick(t, tester, msg.ActionChatMore())
	chooseWizardMenuItem(t, tester, msg.ActionClearCurrent())
	workspaceClick(t, tester, msg.ChatConfirmClear())
	waitComposerFlow(t, s, tester, func() bool { return a.CurrentSessionID() == "" })
	readSessionModelRequest(t, requests, protocol.MethodSessionDetach)
	readSessionModelRequest(t, requests, protocol.MethodSessionDelete)
	noSessionModelRequest(t, requests)
	if !s.composer.stagedChat || s.newChatCWD != folder || s.newChatModelRef != modelOtherRef ||
		!tester.HasText(displayCWD(folder)) || !tester.HasText(shortModelRef(modelOtherRef)) || tester.HasText("Old chat history") {
		t.Fatal("cleared draft did not keep only the original folder and model")
	}

	const firstMessage = "A fresh topic"
	workspaceClick(t, tester, msg.InputPlaceholder())
	tester.Type(firstMessage)
	noSessionModelRequest(t, requests)
	workspaceClick(t, tester, msg.ActionSend())
	waitComposerFlow(t, s, tester, func() bool { return a.CurrentSessionID() == "new-chat" && !s.composer.stagedChat })
	readSessionModelRequest(t, requests, protocol.MethodSessionCreate)
	readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)
	readSessionModelRequest(t, requests, protocol.MethodAgentSendMessage)
	title := decodeSessionModelUpdate(readSessionModelRequest(t, requests, protocol.MethodSessionUpdate))
	if title.SessionID != "new-chat" || title.Title == nil || *title.Title != firstMessage || a.Config().ActiveModel != modelDefaultRef {
		t.Fatalf("first send did not generate a fresh title without changing the global model: %+v", title)
	}
	noSessionModelRequest(t, requests)
}

func TestClearChatDoesNotApplyDraftOptionsWhenDeletionFails(t *testing.T) {
	a, server := connectFake(t)
	if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	id := a.CurrentSessionID()
	s.composer.draft = "unsent"
	before := len(server.Calls())
	s.ClearChat()
	server.FailNext(protocol.MethodSessionDelete, "delete rejected")
	s.commitChatConfirmation()
	finishChatAction(t, s)
	if s.toast == "" || s.composer.draft != "unsent" || s.composer.stagedChat || s.newChatCWD != "" || s.newChatModelRef != "" {
		t.Fatal("failed clear applied success state or discarded the draft")
	}
	if got := server.Calls()[before:]; !slices.Equal(got, []string{protocol.MethodSessionDetach, protocol.MethodSessionDelete}) {
		t.Fatalf("failed clear made unexpected calls: %v", got)
	}
	if items := server.Sessions(); len(items) != 1 || items[0].ID != id {
		t.Fatal("failed clear removed the original session")
	}
}

func TestChatDeleteStaleSelectionAndFailureHandoff(t *testing.T) {
	a, server := connectFake(t)
	ctx := context.Background()
	if err := a.StartChat(ctx, "/example/first"); err != nil {
		t.Fatal(err)
	}
	first := a.CurrentSessionID()
	if err := a.NewChat(ctx, "/example/second"); err != nil {
		t.Fatal(err)
	}
	second := a.CurrentSessionID()
	if err := a.Sessions().Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	s := NewScreen(a, LightTheme())
	s.deleteSession(first)
	if !s.chatConfirmationValid() {
		t.Fatal("expected delete confirmation")
	}
	if err := a.SwitchChat(ctx, first); err != nil {
		t.Fatal(err)
	}
	s.commitChatConfirmation()
	if s.composer.busy() || countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 {
		t.Fatal("stale selection deleted a chat")
	}
	if err := a.SwitchChat(ctx, second); err != nil {
		t.Fatal(err)
	}
	if err := a.Sessions().Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	s.deleteSession(first)
	server.FailNext(protocol.MethodSessionDelete, "delete rejected")
	s.commitChatConfirmation()
	select {
	case apply := <-s.composer.action:
		if s.toast != "" {
			t.Fatal("worker wrote UI state")
		}
		s.composer.action = nil
		apply()
	case <-time.After(5 * time.Second):
		t.Fatal("delete did not finish")
	}
	if s.toast == "" || countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 1 {
		t.Fatal("delete failure was not delivered")
	}
	s.deleteSession(first)
	s.commitChatConfirmation()
	finishChatAction(t, s)
	if countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 2 {
		t.Fatal("delete was not committed")
	}
}

func TestChatClearTargetRejectsChangedAttachment(t *testing.T) {
	a, server := connectFake(t)
	ctx := context.Background()
	if err := a.StartChat(ctx, "/example/first"); err != nil {
		t.Fatal(err)
	}
	store, first := a.Sessions(), a.CurrentSessionID()
	if err := a.NewChat(ctx, "/example/second"); err != nil {
		t.Fatal(err)
	}
	second := a.CurrentSessionID()
	if _, err := a.ClearChatTarget(ctx, store, first); err == nil {
		t.Fatal("stale target accepted")
	}
	if a.CurrentSessionID() != second || countChatCalls(server.Calls(), protocol.MethodSessionDelete) != 0 {
		t.Fatal("stale target affected selection")
	}
}
