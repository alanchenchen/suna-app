package ui

import (
	"encoding/json"
	"net"
	"slices"
	"testing"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestSettingsModelsProviderGroups(t *testing.T) {
	const provider = "example-provider"
	first := protocol.ConfigModel{Provider: provider, Model: "example-default", Protocol: "openai_chat", BaseURL: "https://api.example.com/v1", HasAPIKey: true, APIKeyHint: "hidden-key-hint"}
	second := protocol.ConfigModel{Provider: "anthropic", Model: "other-model"}
	third := protocol.ConfigModel{Provider: provider, Model: "example-second", HasAPIKey: true}
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{first, second, third}, ActiveModel: first.Ref()}
	a, requests := wizardServer(t, config, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		var p protocol.ConfigSetParams
		_ = json.Unmarshal(req.Params, &p)
		updated := config
		updated.ActiveModel = p.ActiveModel
		return &updated, nil
	})
	s := NewSettings(a)
	updates := make(chan func(), 4)
	s.BindWindow(func(apply func()) { updates <- apply })
	t.Cleanup(s.Close)
	old := openModelWizardWithIntent
	t.Cleanup(func() { SetOpenModelWizardWithIntent(old) })
	var intents []ModelWizardIntent
	SetOpenModelWizardWithIntent(func(gotApp *app.App, intent ModelWizardIntent) {
		if gotApp != a {
			t.Fatal("callback got the wrong App")
		}
		intents = append(intents, intent)
	})
	tester := myui.NewTester(s.View, 520, 640)
	tester.SetLocale("en")
	workspaceClick(t, tester, locales.In("en").SettingsModels())
	texts := tester.Texts()
	last := -1
	for _, want := range []string{provider, first.Model, third.Model, "Anthropic", second.Model} {
		i := slices.Index(texts, want)
		if i <= last {
			t.Fatalf("model groups out of order: %v", texts)
		}
		last = i
	}
	if !tester.HasText(locales.In("en").ModelDefault()) || tester.HasText(first.APIKeyHint) {
		t.Fatalf("missing default or displayed credential hint: %v", texts)
	}
	msg := locales.In("en")
	workspaceClick(t, tester, msg.ModelAddProvider())
	workspaceClick(t, tester, msg.ModelAddForProvider(wizardProviderName(provider)))
	workspaceClick(t, tester, msg.ModelAddForProvider(wizardProviderName(second.Provider)))
	chooseModelAction(t, tester, second.Ref(), locales.In("en").ModelEdit())
	if want := []ModelWizardIntent{{NewProvider: true}, {Provider: provider}, {Provider: second.Provider}, {EditRef: second.Ref()}}; !slices.Equal(intents, want) {
		t.Fatalf("wizard intents = %+v, want %+v", intents, want)
	}
	if tester.HasText(msg.ModelDiscover()) || tester.HasText(msg.ModelSetDefault()) || tester.HasText(msg.ActionDelete()) {
		t.Fatalf("unexpected standalone model actions: %v", tester.Texts())
	}
	assertNoWizardRequest(t, requests)

	chooseModelAction(t, tester, third.Ref(), msg.ModelSetDefault())
	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var params protocol.ConfigSetParams
	if err := json.Unmarshal(req.Params, &params); err != nil || params.Action != protocol.ConfigActionActivate || params.ActiveModel != third.Ref() || params.Model != nil {
		t.Fatalf("activate request = %s, err = %v", req.Params, err)
	}
	nextWizardUpdate(t, updates)()
	tester.Frame()
	if a.Config().ActiveModel != third.Ref() {
		t.Fatal("default model was not refreshed from Runtime response")
	}
}

func TestModelWizardDiscoverRequiresCompleteCapability(t *testing.T) {
	for _, missing := range []string{protocol.MethodConfigDiscover, protocol.NotifyConfigModelsResult, protocol.MethodDaemonStatus} {
		t.Run(missing, func(t *testing.T) {
			const provider = "example-provider"
			config := protocol.ConfigParams{Models: []protocol.ConfigModel{{Provider: provider, Model: "example-model", HasAPIKey: true}}}
			a, requests := wizardServer(t, config, nil, nil, missing)
			w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{Provider: provider}))
			tester := myui.NewTester(w.View, 480, 600)
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tester.Frame()
			if w.step != 2 || !tester.HasText(locales.ModelDiscoverUnsupported()) || !tester.HasText(locales.ModelId()) {
				t.Fatalf("no manual fallback: %v", tester.Texts())
			}
			assertNoWizardRequest(t, requests)
		})
	}
}

func TestModelWizardProviderIntent(t *testing.T) {
	const provider = "custom"
	saved := protocol.ConfigModel{Provider: provider, Model: "example-existing", Protocol: "openai_chat", BaseURL: "https://api.example.com/v1", AuthMode: "bearer", HasAPIKey: true}
	added := protocol.ConfigModel{Provider: provider, Model: "example-new"}
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{saved}, ActiveModel: saved.Ref()}
	a, requests := wizardServer(t, config, func(conn net.Conn, req wizardRequest) {
		enc := json.NewEncoder(conn)
		writeWizardReply(enc, req.ID, map[string]string{"status": "processing"}, nil)
		pushWizardModels(enc, protocol.ModelsResultParams{Provider: provider, Models: []string{saved.Model, " " + added.Model + " ", added.Model}})
	}, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		return &protocol.ConfigParams{Models: []protocol.ConfigModel{saved, added}, ActiveModel: saved.Ref()}, nil
	})
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{Provider: provider}))
	tester := myui.NewTester(w.View, 480, 600)
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	assertNoWizardRequest(t, requests)
	workspaceClick(t, tester, locales.ModelSuggestions())
	nextWizardRequest(t, requests, protocol.MethodDaemonStatus)
	req := nextWizardRequest(t, requests, protocol.MethodConfigDiscover)
	if string(req.Params) != `{"provider":"custom"}` {
		t.Fatal("discovery must use the saved provider only")
	}
	nextWizardUpdate(t, updates)()
	tester.Frame()
	if w.step != 2 || tester.HasText(locales.ModelProviderId()) || tester.HasText(locales.ModelApiKey()) {
		t.Fatal("existing provider should skip credential/setup fields")
	}
	if !slices.Equal(w.discovered, []string{added.Model}) {
		t.Fatalf("wrong discovery candidates: %v", w.discovered)
	}
	w.modelID = saved.Model
	w.save()
	if w.err != locales.ModelAlreadyConfigured() {
		t.Fatal("could overwrite an existing model from add flow")
	}
	assertNoWizardRequest(t, requests)
	chooseWizardCandidate(t, tester, added.Model)
	w.contextWindow, w.maxOutput = "16000", "1000"
	w.save()
	req = nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var p protocol.ConfigSetParams
	if err := json.Unmarshal(req.Params, &p); err != nil || p.Model == nil || p.Model.Provider != provider || p.Model.Model != added.Model || p.Model.AuthMode != saved.AuthMode || p.Model.BaseURL != saved.BaseURL || p.APIKey != "" || p.ActiveModel != "" {
		t.Fatal("save did not reuse provider metadata and omit the credential")
	}
	nextWizardUpdate(t, updates)()
	if w.savedModel != added.Model || a.Config().ActiveModel != saved.Ref() {
		t.Fatal("add did not save the model while preserving the default")
	}
	assertNoWizardRequest(t, requests)
}

func TestModelWizardNewProviderIntentIsManual(t *testing.T) {
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{{Provider: "openai", Model: "example-existing", HasAPIKey: true}}}
	a, requests := wizardServer(t, config, nil, nil)
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{NewProvider: true}))
	tester := myui.NewTester(w.View, 480, 600)
	_ = tester.Click("OpenAI")
	assertNoWizardRequest(t, requests)
	workspaceClick(t, tester, locales.ModelCustom())
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	w.providerID = "openai"
	tester.Frame()
	workspaceClick(t, tester, locales.ModelManual())
	if w.step != 1 || w.err != locales.ModelProviderAlreadyConfigured() {
		t.Fatal("new-provider flow allowed reusing a configured ID")
	}
	w.providerID = "example-provider"
	tester.Frame()
	msg := locales.In("en")
	tester.SetLocale("en")
	workspaceText(t, tester, msg.ModelInterfaceChat())
	workspaceText(t, tester, msg.ModelInterfaceHint())
	control := decisionAccess(t, tester, myui.RoleMenuButton, msg.ModelProtocol()).Bounds
	tester.ClickAt(control.X+control.W/2, control.Y+control.H/2)
	if items := tester.Menu(); !slices.Equal(items, []string{msg.ModelInterfaceChat(), msg.ModelInterfaceResponses(), msg.ModelInterfaceMessages()}) {
		t.Fatalf("unexpected interface options: %v", items)
	}
	chooseWizardMenuItem(t, tester, msg.ModelInterfaceResponses())
	if w.protocol != "openai_responses" || tester.HasText(w.protocol) {
		t.Fatal("interface choice changed the wire value or exposed the enum")
	}
	w.apiKey, w.baseURL = wizardTestKey, "https://api.example.com/v1"
	tester.Frame()
	if _, exists := tester.Find(locales.ModelDiscover()); exists {
		t.Fatal("new-provider flow offered discovery")
	}
	workspaceClick(t, tester, locales.ModelManual())
	if w.step != 2 || w.busy != "" {
		t.Fatal("new-provider flow did not open the manual model form")
	}
	assertNoWizardRequest(t, requests)
}

func TestModelWizardFirstModelEnablesDiscovery(t *testing.T) {
	const provider = "example-provider"
	first := protocol.ConfigModel{Provider: provider, Model: "example-first", Protocol: "openai_chat", BaseURL: "https://api.example.com/v1", HasAPIKey: true}
	const nextModel = "org/example-next"
	a, requests := wizardServer(t, protocol.ConfigParams{}, func(conn net.Conn, req wizardRequest) {
		enc := json.NewEncoder(conn)
		writeWizardReply(enc, req.ID, map[string]string{"status": "processing"}, nil)
		pushWizardModels(enc, protocol.ModelsResultParams{Provider: provider, Models: []string{first.Model, nextModel}})
	}, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		return &protocol.ConfigParams{Models: []protocol.ConfigModel{first}, ActiveModel: first.Ref()}, nil
	})
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{NewProvider: true}))
	tester := myui.NewTester(w.View, 480, 600)
	workspaceClick(t, tester, locales.ModelCustom())
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	w.providerID = provider
	tester.Frame()
	w.baseURL, w.apiKey = first.BaseURL, wizardTestKey
	workspaceClick(t, tester, locales.ModelManual())
	if w.step != 2 || w.busy != "" {
		t.Fatal("a new provider should advance directly to manual model entry")
	}
	assertNoWizardRequest(t, requests)
	w.modelID, w.contextWindow, w.maxOutput = first.Model, "16000", "1000"
	workspaceClick(t, tester, locales.ModelSave())
	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var save protocol.ConfigSetParams
	if err := json.Unmarshal(req.Params, &save); err != nil || save.Action != protocol.ConfigActionUpsertModel || save.Model == nil || save.Model.Provider != provider || save.Model.Model != first.Model || save.APIKey != wizardTestKey {
		t.Fatal("the first write must save the real model and its credential together")
	}
	nextWizardUpdate(t, updates)()
	w.Close()

	w, updates = bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{Provider: provider}))
	tester = myui.NewTester(w.View, 480, 600)
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	assertNoWizardRequest(t, requests)
	workspaceClick(t, tester, locales.ModelSuggestions())
	nextWizardRequest(t, requests, protocol.MethodDaemonStatus)
	req = nextWizardRequest(t, requests, protocol.MethodConfigDiscover)
	if string(req.Params) != `{"provider":"example-provider"}` {
		t.Fatal("automatic discovery must use only the saved provider")
	}
	nextWizardUpdate(t, updates)()
	tester.Frame()
	chooseWizardCandidate(t, tester, nextModel)
	if !slices.Equal(w.discovered, []string{nextModel}) || w.modelID != nextModel || w.apiKey != "" || a.Config().ActiveModel != first.Ref() {
		t.Fatal("second add did not offer a new candidate without reusing the credential draft")
	}
	assertNoWizardRequest(t, requests)
}

func TestModelWizardExistingProviderWithoutSavedCredential(t *testing.T) {
	saved := protocol.ConfigModel{Provider: "example-provider", Model: "example-existing", Protocol: "openai_chat", BaseURL: "https://api.example.com/v1"}
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{saved}, ActiveModel: saved.Ref()}
	a, requests := wizardServer(t, config, nil, nil)
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{Provider: saved.Provider}))
	tester := myui.NewTester(w.View, 480, 600)
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	if w.step != 1 || !tester.HasText(locales.ModelApiKey()) || tester.HasText(locales.ModelProviderId()) || w.providerID != saved.Provider {
		t.Fatal("existing provider without a saved key did not open its credential form")
	}
	workspaceClick(t, tester, locales.ModelManual())
	if w.step != 1 || w.err != locales.ModelApiKeyRequired() {
		t.Fatal("existing provider without a saved credential accepted an empty key")
	}
	w.apiKey = wizardTestKey
	workspaceClick(t, tester, locales.ModelManual())
	if w.step != 2 || w.busy != "" {
		t.Fatal("newly entered credential did not advance to manual entry")
	}
	assertNoWizardRequest(t, requests)

	// 如果外部客户端在向导打开后更改端点，不使用之前读取的元数据保存。
	saved.BaseURL = "https://api.example.com/other/v1"
	a.HandleConfigState(protocol.ConfigParams{Models: []protocol.ConfigModel{saved}})
	w.modelID, w.contextWindow, w.maxOutput = "example-new", "16000", "1000"
	w.save()
	if w.err != locales.ModelConfigChanged() {
		t.Fatal("stale provider metadata did not block the save")
	}
	assertNoWizardRequest(t, requests)
}

func assertNoWizardRequest(t *testing.T, requests <-chan wizardRequest) {
	t.Helper()
	select {
	case req := <-requests:
		t.Fatalf("unexpected %s request", req.Method)
	default:
	}
}
