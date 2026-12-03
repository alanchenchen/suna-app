package ui

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

const (
	modelDefaultRef = "example-provider/example-default"
	modelDraftRef   = "example-provider/example-draft"
	modelOtherRef   = "example-provider/example-other"
)

type sessionModelRequest struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// sessionModelRuntime 用公开会话方法测试模型与会话交互，所有 UI 动作都经过 NDJSON。
func sessionModelRuntime(t *testing.T, update bool, handle func(*json.Encoder, sessionModelRequest) (any, string)) (*app.App, <-chan sessionModelRequest, net.Conn) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requests := make(chan sessionModelRequest, 32)
	connections := make(chan net.Conn, 1)
	methods := append(slices.Clone(protocol.RequiredMethods), protocol.MethodConfigGet, protocol.MethodConfigSet,
		protocol.MethodSessionDetach, protocol.MethodSessionDelete)
	if update {
		methods = append(methods, protocol.MethodSessionUpdate)
	}
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		connections <- conn
		for {
			var req sessionModelRequest
			if err := dec.Decode(&req); err != nil {
				return
			}
			var result any
			var message string
			switch req.Method {
			case protocol.MethodRuntimeHello:
				result = protocol.HelloResult{Catalog: protocol.Catalog{
					Methods: methods, Notifications: []string{protocol.NotifySessionUpdated},
				}}
			case protocol.MethodConfigGet:
				result = protocol.ConfigParams{ActiveModel: modelDefaultRef, Models: []protocol.ConfigModel{
					{Provider: "example-provider", Model: "example-default"},
					{Provider: "example-provider", Model: "example-draft"},
					{Provider: "example-provider", Model: "example-other"},
				}}
			default:
				select {
				case requests <- req:
				case <-t.Context().Done():
					return
				}
				result, message = handle(enc, req)
			}
			reply := map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}
			if message != "" {
				delete(reply, "result")
				reply["error"] = protocol.RPCError{Code: -32602, Message: message}
			}
			if err := enc.Encode(reply); err != nil {
				return
			}
		}
	}()
	a := app.New()
	a.SetEndpointForTest(listener.Addr().String())
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	return a, requests, <-connections
}

func readSessionModelRequest(t *testing.T, requests <-chan sessionModelRequest, method string) sessionModelRequest {
	t.Helper()
	select {
	case req := <-requests:
		if req.Method != method {
			t.Fatalf("RPC = %s, want %s", req.Method, method)
		}
		return req
	case <-time.After(time.Second):
		t.Fatalf("missing RPC %s", method)
		return sessionModelRequest{}
	}
}

func noSessionModelRequest(t *testing.T, requests <-chan sessionModelRequest) {
	t.Helper()
	select {
	case req := <-requests:
		t.Fatalf("unexpected RPC %s", req.Method)
	default:
	}
}

func sessionModelSnapshot(id, ref string) protocol.SessionSnapshot {
	return protocol.SessionSnapshot{Session: protocol.SessionInfo{
		ID: id, Title: "Example chat", ModelRef: ref, Status: protocol.SessionStatusIdle, ClientCount: 1,
	}}
}

func decodeSessionModelUpdate(req sessionModelRequest) protocol.SessionUpdateParams {
	var p protocol.SessionUpdateParams
	_ = json.Unmarshal(req.Params, &p)
	return p
}

func pushSessionModel(enc *json.Encoder, info protocol.SessionInfo) error {
	return enc.Encode(map[string]any{"jsonrpc": "2.0", "method": protocol.NotifySessionUpdated,
		"params": map[string]any{"session": info}})
}

func clickSessionModel(t *testing.T, tester *ui.Tester, labels ...string) {
	t.Helper()
	for _, label := range labels {
		if err := tester.Click(label); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSessionModelDraftMenuParksAndRetriesPartialCreate(t *testing.T) {
	prior := sessionModelSnapshot("original", modelOtherRef)
	draft := sessionModelSnapshot("draft", modelDefaultRef)
	created := false
	attached := ""
	attempts := 0
	a, requests, _ := sessionModelRuntime(t, true, func(_ *json.Encoder, req sessionModelRequest) (any, string) {
		switch req.Method {
		case protocol.MethodSessionAttach:
			var p protocol.SessionAttachParams
			_ = json.Unmarshal(req.Params, &p)
			attached = p.SessionID
			if attached == prior.Session.ID {
				return prior, ""
			}
			if attached == draft.Session.ID && created {
				return draft, ""
			}
		case protocol.MethodSessionCreate:
			var fields map[string]json.RawMessage
			_ = json.Unmarshal(req.Params, &fields)
			if created || len(fields) != 1 || len(fields["cwd"]) == 0 {
				return nil, "unexpected extra session or unsupported create parameter"
			}
			created, attached = true, draft.Session.ID
			return draft, ""
		case protocol.MethodSessionUpdate:
			p := decodeSessionModelUpdate(req)
			if p.SessionID != attached || attached != draft.Session.ID || p.ModelRef == nil || *p.ModelRef != modelDraftRef {
				return nil, "wrong model or session"
			}
			attempts++
			switch attempts {
			case 1:
				return nil, "selected model temporarily unavailable"
			case 2:
				// A successful RPC without the requested authoritative value is not enough to send.
				return draft, ""
			}
			draft.Session.ModelRef = *p.ModelRef
			return draft, ""
		case protocol.MethodAgentSendMessage:
			if attached != draft.Session.ID || draft.Session.ModelRef != modelDraftRef {
				return nil, "message was sent without the selected model"
			}
			return map[string]string{"status": "processing"}, ""
		}
		return nil, "unexpected request"
	})
	if err := a.SwitchChat(t.Context(), prior.Session.ID); err != nil {
		t.Fatal(err)
	}
	readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Button(c, "Open original chat").OnClick(func() { screen.switchChat(prior.Session.ID) })
			ui.Box(c).FillWidth().Grow(1).Children(func() { screen.View(c) })
		})
	}, 720, 860)

	screen.NewChat()
	tester.Frame()
	clickSessionModel(t, tester, "example-default", "example-draft")
	noSessionModelRequest(t, requests)
	// A model-only draft must survive parking just like text, cwd, and images.
	clickSessionModel(t, tester, "Open original chat")
	if !tester.HasText("example-other") || screen.newChatModelRef != "" {
		t.Fatal("parked draft leaked into the existing session")
	}
	screen.NewChat()
	tester.Frame()
	if !tester.HasText("example-draft") {
		t.Fatal("model selection was lost when restoring the staged draft")
	}
	noSessionModelRequest(t, requests)
	clickSessionModel(t, tester, "example-draft", locales.ModelDefault())
	if !tester.HasText("example-default") {
		t.Fatal("resetting selection did not return to the Runtime's default")
	}
	clickSessionModel(t, tester, "example-default", "example-draft", locales.InputPlaceholder())
	tester.Type("the first turn")
	for i, message := range []string{"selected model temporarily unavailable", "runtime did not confirm"} {
		clickSessionModel(t, tester, locales.ActionSend())
		waitComposerFlow(t, screen, tester, func() bool { return tester.HasText(message) })
		if screen.composer.Draft() != "the first turn" || screen.composer.createdSessionID != "draft" ||
			a.CurrentSessionID() != prior.Session.ID || !tester.HasText("example-draft") {
			t.Fatalf("failure %d lost the staged selection, input, retry ID, or prior attachment", i)
		}
		if i == 0 {
			readSessionModelRequest(t, requests, protocol.MethodSessionCreate)
		} else {
			readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
		}
		readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)
		readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
		noSessionModelRequest(t, requests)
	}
	clickSessionModel(t, tester, locales.ActionSend())
	waitComposerFlow(t, screen, tester, func() bool { return !screen.composer.stagedChat })
	readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
	readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)
	readSessionModelRequest(t, requests, protocol.MethodAgentSendMessage)
	noSessionModelRequest(t, requests)
	if screen.newChatModelRef != "" || screen.composer.createdSessionID != "" ||
		!tester.HasText("example-draft") || !tester.HasText("the first turn") || a.Config().ActiveModel != modelDefaultRef {
		t.Fatal("accepted draft leaked selection, changed the default, or showed the wrong session model")
	}
	screen.NewChat()
	tester.Frame()
	if !tester.HasText("example-default") {
		t.Fatal("new draft inherited the previous session's selection")
	}
}

func TestSessionModelExistingLabelUsesResultAndPush(t *testing.T) {
	original := sessionModelSnapshot("original", "")
	sent := 0
	a, requests, conn := sessionModelRuntime(t, true, func(enc *json.Encoder, req sessionModelRequest) (any, string) {
		switch req.Method {
		case protocol.MethodSessionAttach:
			return original, ""
		case protocol.MethodSessionUpdate:
			p := decodeSessionModelUpdate(req)
			if p.SessionID != original.Session.ID || p.ModelRef == nil || p.Title != nil {
				return nil, "invalid model request"
			}
			sent++
			switch sent {
			case 1:
				return nil, "runtime rejected the model switch"
			case 2:
				return sessionModelSnapshot(original.Session.ID, *p.ModelRef), ""
			case 3:
				// A concurrent update arrived with newer state while the RPC reply was in flight.
				latest := sessionModelSnapshot(original.Session.ID, modelDefaultRef).Session
				_ = pushSessionModel(enc, latest)
				return sessionModelSnapshot(original.Session.ID, *p.ModelRef), ""
			}
		}
		return nil, "unexpected request"
	})
	if err := a.SwitchChat(t.Context(), original.Session.ID); err != nil {
		t.Fatal(err)
	}
	readSessionModelRequest(t, requests, protocol.MethodSessionAttach)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	if tester.HasText("example-default") || !tester.HasText(locales.ModelPickModel()) {
		t.Fatal("unknown existing model was presented as the global default")
	}
	clickSessionModel(t, tester, locales.ModelPickModel(), "example-draft")
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("runtime rejected the model switch") })
	readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)
	if !tester.HasText(locales.ModelPickModel()) || tester.HasText("example-draft") {
		t.Fatal("rejected switch displayed the requested model")
	}
	clickSessionModel(t, tester, locales.ModelPickModel(), "example-draft")
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("example-draft") })
	readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)

	clickSessionModel(t, tester, "example-draft", "example-other")
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("example-default") })
	readSessionModelRequest(t, requests, protocol.MethodSessionUpdate)
	if tester.HasText("example-other") || a.Sessions().Current().ModelRef != modelDefaultRef {
		t.Fatal("an in-flight result overwrote newer authoritative metadata")
	}

	updates := json.NewEncoder(conn)
	running := sessionModelSnapshot(original.Session.ID, modelOtherRef).Session
	running.Status = protocol.SessionStatusRunning
	if err := pushSessionModel(updates, running); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("example-other") })
	tester.Frame()
	assertSessionModelMenuDisabled(t, tester, "example-other")
	if err := a.SwitchSessionModel(t.Context(), original.Session.ID, modelDraftRef); err == nil {
		t.Fatal("model mutation permitted for a Runtime-active session")
	}
	noSessionModelRequest(t, requests)

	// A read-only run can arrive before the global status update. Block in that window too.
	running.Status = protocol.SessionStatusIdle
	if err := pushSessionModel(updates, running); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return a.CanSwitchSessionModel(original.Session.ID) })
	if err := updates.Encode(map[string]any{"jsonrpc": "2.0", "method": protocol.NotifyAgentRun,
		"params": protocol.AgentRunParams{SessionID: original.Session.ID, RunID: "example-run", State: protocol.AgentRunRunning}}); err != nil {
		t.Fatal(err)
	}
	waitComposerFlow(t, screen, tester, func() bool { return a.Timeline().Run().Active() })
	tester.Frame()
	assertSessionModelMenuDisabled(t, tester, "example-other")
	if err := a.SwitchSessionModel(t.Context(), original.Session.ID, modelDraftRef); err == nil {
		t.Fatal("model mutation permitted for a read-only run")
	}
	noSessionModelRequest(t, requests)
}

func assertSessionModelMenuDisabled(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	node, ok := tester.AccessByRole(ui.RoleMenuButton, label)
	if !ok || !node.Disabled {
		t.Fatalf("model menu %q missing or enabled: %+v", label, node)
	}
}

func TestSessionModelRequiresAdvertisedUpdate(t *testing.T) {
	a, requests, _ := sessionModelRuntime(t, false, func(_ *json.Encoder, req sessionModelRequest) (any, string) {
		switch req.Method {
		case protocol.MethodSessionCreate:
			return sessionModelSnapshot("default-session", modelDefaultRef), ""
		case protocol.MethodAgentSendMessage:
			return map[string]string{"status": "processing"}, ""
		}
		return nil, "unexpected request"
	})
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	assertSessionModelMenuDisabled(t, tester, "example-default")
	if id, err := a.PrepareDraftChat(t.Context(), "", "", t.TempDir(), modelDraftRef); id != "" || err == nil {
		t.Fatal("draft with unsupported override reached session creation")
	}
	noSessionModelRequest(t, requests)
	tester.Type("use the default model")
	clickSessionModel(t, tester, locales.ActionSend())
	waitComposerFlow(t, screen, tester, func() bool { return tester.HasText("use the default model") })
	readSessionModelRequest(t, requests, protocol.MethodSessionCreate)
	readSessionModelRequest(t, requests, protocol.MethodAgentSendMessage)
	noSessionModelRequest(t, requests)
}
