package ui

import (
	"context"
	"encoding/json"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

const wizardTestKey = "<API_KEY>"

type wizardRequest struct {
	ID     int64           `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

// 启动最小 NDJSON 对端，返回连接自己的发现结果并记录真实 wire 请求。
// 不联系 Runtime、模型服务或本机配置文件。
func wizardServer(t *testing.T, config protocol.ConfigParams, discover func(net.Conn, wizardRequest), save func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError), omitted ...string) (*app.App, <-chan wizardRequest) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	t.Cleanup(cancel)
	requests := make(chan wizardRequest, 32)
	methods := append(slices.Clone(protocol.RequiredMethods), protocol.MethodConfigGet, protocol.MethodConfigSet, protocol.MethodConfigDiscover, protocol.MethodDaemonStatus)
	methods = slices.DeleteFunc(methods, func(method string) bool { return slices.Contains(omitted, method) })
	notifications := []string{protocol.NotifyConfigModelsResult}
	if slices.Contains(omitted, protocol.NotifyConfigModelsResult) {
		notifications = nil
	}
	var configMu sync.Mutex
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func() {
				defer conn.Close()
				stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
				defer stop()
				dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
				for {
					var req wizardRequest
					if err := dec.Decode(&req); err != nil {
						return
					}
					if req.Method != protocol.MethodRuntimeHello {
						select {
						case requests <- req:
						case <-ctx.Done():
							return
						}
					}
					switch req.Method {
					case protocol.MethodRuntimeHello:
						writeWizardReply(enc, req.ID, protocol.HelloResult{Catalog: protocol.Catalog{
							Methods: methods, Notifications: notifications,
						}}, nil)
					case protocol.MethodConfigGet:
						configMu.Lock()
						current := config
						configMu.Unlock()
						writeWizardReply(enc, req.ID, current, nil)
					case protocol.MethodConfigSet:
						if save == nil {
							writeWizardReply(enc, req.ID, nil, &protocol.RPCError{Code: -32600, Message: "unexpected save"})
						} else {
							result, rpcErr := save(req)
							if result != nil && rpcErr == nil {
								configMu.Lock()
								config = *result
								configMu.Unlock()
							}
							writeWizardReply(enc, req.ID, result, rpcErr)
						}
					case protocol.MethodDaemonStatus:
						writeWizardReply(enc, req.ID, protocol.DaemonStatusResult{TCPEndpoint: listener.Addr().String()}, nil)
					case protocol.MethodConfigDiscover:
						if discover != nil {
							discover(conn, req)
						} else {
							writeWizardReply(enc, req.ID, nil, &protocol.RPCError{Code: -32600, Message: "unexpected discovery"})
						}
					}
				}
			}()
		}
	}()
	a := app.New()
	a.SetEndpointForTest(listener.Addr().String())
	t.Cleanup(func() { _ = a.Close() })
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	// 启动读取配置是独立于向导的真实请求，先断言再检查向导触发的 RPC。
	select {
	case req := <-requests:
		if req.Method != protocol.MethodConfigGet {
			t.Fatalf("startup request = %s, want %s", req.Method, protocol.MethodConfigGet)
		}
	case <-ctx.Done():
		t.Fatal("startup config request missing")
	}
	return a, requests
}

func writeWizardReply(enc *json.Encoder, id int64, result any, rpcErr *protocol.RPCError) {
	reply := map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
	if rpcErr != nil {
		delete(reply, "result")
		reply["error"] = rpcErr
	}
	_ = enc.Encode(reply)
}

func pushWizardModels(enc *json.Encoder, p protocol.ModelsResultParams) {
	_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "method": protocol.NotifyConfigModelsResult, "params": p})
}

func newTestWizard(t *testing.T, a *app.App) (*ModelWizard, <-chan func()) {
	t.Helper()
	w := NewModelWizard(a)
	return bindTestWizard(t, w)
}

func bindTestWizard(t *testing.T, w *ModelWizard) (*ModelWizard, <-chan func()) {
	t.Helper()
	updates := make(chan func(), 4)
	w.BindWindow(LightTheme(), func(apply func()) { updates <- apply }, nil)
	t.Cleanup(w.Close)
	return w, updates
}

func nextWizardUpdate(t *testing.T, updates <-chan func()) func() {
	t.Helper()
	select {
	case apply := <-updates:
		return apply
	case <-time.After(2 * time.Second):
		t.Fatal("wizard did not dispatch a window update")
		return nil
	}
}

func nextWizardRequest(t *testing.T, requests <-chan wizardRequest, method string) wizardRequest {
	t.Helper()
	select {
	case req := <-requests:
		if req.Method != method {
			t.Fatalf("request = %s, want %s", req.Method, method)
		}
		return req
	case <-time.After(2 * time.Second):
		t.Fatalf("missing %s request", method)
		return wizardRequest{}
	}
}

func TestModelWizardManualSave(t *testing.T) {
	for _, tc := range []struct {
		name, before, after   string
		makeDefault, failSave bool
	}{
		{name: "initial default", after: "example-provider/example-model"},
		{name: "preserve default", before: "openai/existing-model", after: "openai/existing-model"},
		{name: "set default", before: "openai/existing-model", after: "example-provider/example-model", makeDefault: true},
		{name: "rejected save", failSave: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := protocol.ConfigParams{ActiveModel: tc.before}
			a, requests := wizardServer(t, config, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				if tc.failSave {
					return nil, &protocol.RPCError{Code: -32600, Message: "save rejected: " + wizardTestKey}
				}
				return &protocol.ConfigParams{ActiveModel: tc.after, Models: []protocol.ConfigModel{
					{Provider: "example-provider", Model: "example-model", HasAPIKey: true},
				}}, nil
			})
			w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{NewProvider: true}))
			tester := myui.NewTester(w.View, 400, 460)
			if err := tester.Click(locales.ModelCustom()); err != nil {
				t.Fatal(err)
			}
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tester.Frame()
			for _, label := range []string{locales.ModelProviderId(), locales.ModelBaseUrl(), locales.ModelApiKey(), locales.ModelManual()} {
				if !tester.HasText(label) {
					t.Fatalf("custom credential form missing %q", label)
				}
			}
			w.providerID, w.credentialProvider, w.baseURL = " example-provider ", "example-provider", "https://api.example.com/v1?bad"
			w.continueToModel()
			if w.step != 1 || w.err != locales.ModelBaseUrlInvalid() {
				t.Fatal("invalid base URL was accepted")
			}
			w.baseURL = " https://api.example.com/v1 "
			w.continueToModel()
			if w.step != 1 || w.err != locales.ModelApiKeyRequired() {
				t.Fatal("missing key was accepted for a new provider")
			}
			w.apiKey = " " + wizardTestKey + " "
			tester.Frame()
			if err := tester.Click(locales.ModelManual()); err != nil {
				t.Fatal(err)
			}
			if w.step != 2 || w.busy != "" {
				t.Fatal("manual path attempted discovery or did not advance")
			}
			w.save()
			if w.err != locales.ModelPickRequired() {
				t.Fatal("empty model ID was accepted")
			}
			w.modelID, w.contextWindow, w.maxOutput = " example-model ", "8192", "8192"
			w.save()
			if w.err != locales.ModelLimitsInvalid() {
				t.Fatal("invalid limits were accepted")
			}
			w.contextWindow, w.makeDefault = "128000", tc.makeDefault
			w.save()
			w.save() // Double-click must not submit another request.
			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			var p protocol.ConfigSetParams
			if err := json.Unmarshal(req.Params, &p); err != nil {
				t.Fatal(err)
			}
			wantActive := ""
			if tc.makeDefault {
				wantActive = tc.after
			}
			if p.Model == nil || p.Action != protocol.ConfigActionUpsertModel || p.APIKey != wizardTestKey || p.ActiveModel != wantActive ||
				p.Model.Provider != "example-provider" || p.Model.Model != "example-model" || p.Model.BaseURL != "https://api.example.com/v1" ||
				p.Model.ContextWindow != 128000 || p.Model.MaxOutputTokens != 8192 || p.Model.Protocol != "openai_chat" {
				t.Fatal("unexpected model save payload")
			}
			apply := nextWizardUpdate(t, updates)
			if w.busy != locales.ModelSaving() || w.savedModel != "" {
				t.Fatal("worker changed UI state before window dispatch")
			}
			apply()
			if tc.failSave {
				if w.savedModel != "" || w.busy != "" || !strings.Contains(w.err, "save rejected") || strings.Contains(w.err, wizardTestKey) {
					t.Fatal("failed save did not leave a redacted, retryable state")
				}
			} else if w.savedModel != "example-model" || w.apiKey != "" || a.Config().ActiveModel != tc.after {
				t.Fatal("save was not reflected in both wizard and App")
			}
			select {
			case extra := <-requests:
				t.Fatalf("unexpected request after save: %s", extra.Method)
			default:
			}
		})
	}
}

func TestModelWizardDiscoverUsingSavedCredential(t *testing.T) {
	for _, tc := range []struct {
		name, message string
		ids           []string
	}{
		{name: "early result", ids: []string{"example-model", "", "example-model"}},
		{name: "empty result"},
		{name: "provider error", message: "discovery denied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := protocol.ConfigParams{ActiveModel: "openai/existing-model", Models: []protocol.ConfigModel{
				{Provider: "openai", Model: "existing-model", BaseURL: "https://api.example.com/v1", Protocol: "openai_chat", HasAPIKey: true, APIKeyHint: "••••"},
			}}
			a, requests := wizardServer(t, config, func(conn net.Conn, req wizardRequest) {
				enc := json.NewEncoder(conn)
				pushWizardModels(enc, protocol.ModelsResultParams{Provider: "anthropic", Models: []string{"wrong-model"}})
				pushWizardModels(enc, protocol.ModelsResultParams{Provider: "openai", Models: tc.ids, ErrorMessage: tc.message})
				writeWizardReply(enc, req.ID, map[string]string{"status": "processing"}, nil)
			}, nil)
			w, updates := newTestWizard(t, a)
			w.selectProvider(wizardProviders[0])
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tester := myui.NewTester(w.View, 480, 600)
			if w.baseURL != config.Models[0].BaseURL || w.apiKey != "" || w.protocol != config.Models[0].Protocol {
				t.Fatal("saved provider metadata was not used or key hint was copied to input")
			}
			tester.Frame()
			workspaceClick(t, tester, locales.ModelSuggestions())
			nextWizardRequest(t, requests, protocol.MethodDaemonStatus)
			req := nextWizardRequest(t, requests, protocol.MethodConfigDiscover)
			if string(req.Params) != `{"provider":"openai"}` {
				t.Fatal("discovery must send only the provider")
			}
			nextWizardUpdate(t, updates)()
			if w.busy != "" || w.step != 2 {
				t.Fatal("discovery should leave an editable model step")
			}
			switch {
			case tc.message != "":
				if w.discoveryMessage != locales.ModelDiscoverError() {
					t.Fatal("discovery error was not surfaced")
				}
			case len(tc.ids) == 0:
				if w.discoveryMessage != locales.ModelDiscoverEmpty() {
					t.Fatal("missing empty discovery hint")
				}
			default:
				if !slices.Equal(w.discovered, []string{"example-model"}) {
					t.Fatalf("discovered = %v", w.discovered)
				}
				tester.Frame()
				chooseWizardCandidate(t, tester, "example-model")
				if w.modelID != "example-model" {
					t.Fatal("could not choose discovered model")
				}
			}
		})
	}
}

func TestModelWizardCloseIsolatesLateDiscovery(t *testing.T) {
	connections := make(chan net.Conn, 2)
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{{Provider: "openai", Model: "saved", BaseURL: "https://api.example.com/v1", HasAPIKey: true}}}
	a, requests := wizardServer(t, config, func(conn net.Conn, req wizardRequest) {
		writeWizardReply(json.NewEncoder(conn), req.ID, map[string]string{"status": "processing"}, nil)
		connections <- conn
	}, nil)
	start := func() (*ModelWizard, <-chan func(), net.Conn) {
		w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{Provider: "openai"}))
		tester := myui.NewTester(w.View, 480, 600)
		nextWizardRequest(t, requests, protocol.MethodConfigGet)
		nextWizardUpdate(t, updates)()
		tester.Frame()
		workspaceClick(t, tester, locales.ModelSuggestions())
		nextWizardRequest(t, requests, protocol.MethodDaemonStatus)
		nextWizardRequest(t, requests, protocol.MethodConfigDiscover)
		select {
		case conn := <-connections:
			return w, updates, conn
		case <-time.After(2 * time.Second):
			t.Fatal("no connection for discovery")
			return nil, nil, nil
		}
	}
	first, updatesFirst, oldConn := start()
	first.Close()
	second, updatesSecond, newConn := start()
	if oldConn == newConn {
		t.Fatal("provider-only notifications cannot be correlated on a reused connection")
	}
	pushWizardModels(json.NewEncoder(oldConn), protocol.ModelsResultParams{Provider: "openai", Models: []string{"late-model"}})
	pushWizardModels(json.NewEncoder(newConn), protocol.ModelsResultParams{Provider: "openai", Models: []string{"current-model"}})
	nextWizardUpdate(t, updatesFirst)()
	nextWizardUpdate(t, updatesSecond)()
	if len(first.discovered) != 0 || !slices.Equal(second.discovered, []string{"current-model"}) {
		t.Fatalf("first = %v, second = %v", first.discovered, second.discovered)
	}
}

func TestModelWizardSavedKeyReuse(t *testing.T) {
	saved := protocol.ConfigModel{
		Provider: "anthropic", Model: "existing-model", Protocol: "anthropic", AuthMode: "bearer",
		BaseURL: "https://api.example.com", ContextWindow: 128000, MaxOutputTokens: 8192,
		HasAPIKey: true, APIKeyHint: "••••", Strengths: []string{"summaries"},
	}
	config := protocol.ConfigParams{ActiveModel: saved.Ref(), Models: []protocol.ConfigModel{saved}}
	a, requests := wizardServer(t, config, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		updated := saved
		updated.ContextWindow = 256000
		return &protocol.ConfigParams{ActiveModel: saved.Ref(), Models: []protocol.ConfigModel{updated}}, nil
	})
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: saved.Ref()}))
	tester := myui.NewTester(w.View, 480, 600)
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	w.contextWindow = "256000"
	workspaceClick(t, tester, locales.ModelSave())
	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var params map[string]json.RawMessage
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatal(err)
	}
	if _, sent := params["api_key"]; sent {
		t.Fatal("save must not resend or clear the stored credential")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(params["model"], &fields); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"has_api_key", "api_key_hint", "strengths", "subtask_for", "reasoning"} {
		if _, sent := fields[field]; sent {
			t.Fatalf("save overwrites an unedited field: %s", field)
		}
	}
	if string(params["model_ref"]) != `"anthropic/existing-model"` || string(fields["context_window"]) != "256000" || len(fields) != 1 || len(params) != 3 {
		t.Fatal("edit did not target the exact ref with only the changed field")
	}
	nextWizardUpdate(t, updates)()
	if w.savedModel != saved.Model {
		t.Fatal("save with a stored credential was not confirmed")
	}

	// The settings action is still a standalone activation, not a save or session switch.
	if err := a.SetActiveModel(t.Context(), a.Hello(), saved.Ref()); err != nil {
		t.Fatal(err)
	}
	req = nextWizardRequest(t, requests, protocol.MethodConfigSet)
	params = nil
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatal(err)
	}
	if string(params["action"]) != `"activate_model"` || string(params["active_model"]) != `"anthropic/existing-model"` || len(params) != 2 {
		t.Fatal("standalone activation sent an invalid payload")
	}
}
