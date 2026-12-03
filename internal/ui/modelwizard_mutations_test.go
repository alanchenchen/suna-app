package ui

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func chooseModelAction(t *testing.T, tester *myui.Tester, ref, action string) {
	t.Helper()
	workspaceClick(t, tester, locales.In("en").ModelActions(ref))
	chooseWizardMenuItem(t, tester, action)
}

func chooseWizardCandidate(t *testing.T, tester *myui.Tester, id string) {
	t.Helper()
	if !tester.HasText(id) {
		workspaceClick(t, tester, locales.ModelSuggestions())
	}
	workspaceClick(t, tester, id)
}

func chooseWizardMenuItem(t *testing.T, tester *myui.Tester, label string) {
	t.Helper()
	if err := tester.ChooseMenuItem(label); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsModelsDeleteConfirmation(t *testing.T) {
	target := protocol.ConfigModel{Provider: "example-provider", Model: "org/example-model", HasAPIKey: true}
	sibling := protocol.ConfigModel{Provider: target.Provider, Model: "example-sibling", HasAPIKey: true}
	other := protocol.ConfigModel{Provider: "openai", Model: target.Model, HasAPIKey: true}
	for _, tc := range []struct {
		name        string
		before      []protocol.ConfigModel
		active      string
		wantDefault string
		defaultNote bool
		stale       bool
	}{
		{name: "delete non-default with shared credential", before: []protocol.ConfigModel{target, other, sibling}, active: other.Ref(), wantDefault: other.Ref()},
		{name: "runtime chooses first remaining default", before: []protocol.ConfigModel{target, other, sibling}, active: target.Ref(), wantDefault: other.Ref(), defaultNote: true},
		{name: "last model keeps provider credential", before: []protocol.ConfigModel{target}, active: target.Ref(), defaultNote: true},
		{name: "stale default requires a new confirmation", before: []protocol.ConfigModel{target, other, sibling}, active: target.Ref(), stale: true, defaultNote: true, wantDefault: other.Ref()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := protocol.ConfigParams{Models: tc.before, ActiveModel: tc.active}
			remaining := slices.DeleteFunc(slices.Clone(config.Models), func(model protocol.ConfigModel) bool { return model.Ref() == target.Ref() })
			a, requests := wizardServer(t, config, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				return &protocol.ConfigParams{Models: remaining, ActiveModel: tc.wantDefault}, nil
			})
			s := NewSettings(a)
			s.tab = SettingsModels
			updates := make(chan func(), 2)
			s.BindWindow(func(apply func()) { updates <- apply })
			t.Cleanup(s.Close)
			tester := myui.NewTester(s.View, 460, 560)
			tester.SetLocale("en")
			msg := locales.In("en")
			for _, cancel := range []bool{true, false} {
				chooseModelAction(t, tester, target.Ref(), msg.ActionDelete())
				if !tester.HasText(locales.In("en").ModelDeleteConfirm(target.Ref())) || (tc.defaultNote && !tester.HasText(modelDefaultAfterDelete(locales.In("en"), tc.wantDefault))) {
					t.Fatalf("confirmation missing exact target or default impact: %v", tester.Texts())
				}
				assertNoWizardRequest(t, requests)
				if cancel {
					workspaceClick(t, tester, msg.ActionCancel())
					assertNoWizardRequest(t, requests)
				}
			}
			if tc.stale {
				config.ActiveModel = other.Ref()
				a.HandleConfigState(config)
				tester.Frame()
				if !tester.HasText(locales.ModelConfigChanged()) || tester.HasText(locales.In("en").ModelDeleteConfirm(target.Ref())) {
					t.Fatalf("changed default did not dismiss confirmation: %v", tester.Texts())
				}
				assertNoWizardRequest(t, requests)
				return
			}
			workspaceClick(t, tester, msg.ActionDelete())
			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			if want := `{"action":"delete_model","model_ref":"example-provider/org/example-model"}`; string(req.Params) != want {
				t.Fatalf("delete sent the wrong ref or requested credential/default mutation: %s", req.Params)
			}
			nextWizardUpdate(t, updates)()
			tester.Frame()
			if s.err != "" || a.Config().ActiveModel != tc.wantDefault || len(a.Config().Models) != len(remaining) {
				t.Fatalf("delete did not publish Runtime configuration: %+v, %s", a.Config(), s.err)
			}
			for i, model := range a.Config().Models {
				if model.Ref() != remaining[i].Ref() || !model.HasAPIKey {
					t.Fatal("delete did not preserve other models and credential status")
				}
			}
			assertNoWizardRequest(t, requests)
		})
	}
}

func TestModelWizardEditSelectsExactRefAndResetsReasoning(t *testing.T) {
	other := protocol.ConfigModel{Provider: "openai", Model: "org/example-model", ContextWindow: 8192, MaxOutputTokens: 1000, HasAPIKey: true}
	target := protocol.ConfigModel{Provider: "anthropic", Model: other.Model, Protocol: "anthropic", BaseURL: "https://api.example.com", ContextWindow: 16000, MaxOutputTokens: 2000, HasAPIKey: true, Reasoning: map[string]any{"custom": true}}
	base := protocol.ConfigParams{Models: []protocol.ConfigModel{other, target}, ActiveModel: other.Ref()}
	for _, stale := range []bool{false, true} {
		name := "explicit clear and key replacement"
		if stale {
			name = "changed target rejects edit"
		}
		t.Run(name, func(t *testing.T) {
			a, requests := wizardServer(t, base, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				changed := target
				changed.Reasoning = nil
				return &protocol.ConfigParams{Models: []protocol.ConfigModel{other, changed}, ActiveModel: other.Ref()}, nil
			})
			w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: target.Ref()}))
			tester := myui.NewTester(w.View, 480, 600)
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tester.Frame()
			if w.contextWindow != "16000" || w.maxOutput != "2000" || !tester.HasText(target.Ref()) || !tester.HasText(locales.ModelSavedKey()) || tester.HasText(locales.ModelSetDefault()) || tester.HasText(locales.ModelId()) {
				t.Fatalf("edit did not preload the exact model with locked identity: %v", tester.Texts())
			}
			workspaceClick(t, tester, locales.ModelReasoningCustomShort())
			chooseWizardMenuItem(t, tester, locales.ModelReasoningDefault())
			w.apiKey = wizardTestKey
			if stale {
				changed := target
				changed.ContextWindow++
				a.HandleConfigState(protocol.ConfigParams{Models: []protocol.ConfigModel{other, changed}, ActiveModel: base.ActiveModel})
			}
			workspaceClick(t, tester, locales.ModelSave())
			if stale {
				nextWizardUpdate(t, updates)()
				if w.err != locales.ModelConfigChanged() || w.savedModel != "" {
					t.Fatal("stale shared-credential edit was not blocked")
				}
				assertNoWizardRequest(t, requests)
				return
			}
			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			var params map[string]json.RawMessage
			if err := json.Unmarshal(req.Params, &params); err != nil {
				t.Fatal(err)
			}
			var key string
			_ = json.Unmarshal(params["api_key"], &key)
			if len(params) != 4 || string(params["action"]) != `"upsert_model"` || string(params["model_ref"]) != `"anthropic/org/example-model"` || string(params["model"]) != `{"reasoning":{}}` || key != wizardTestKey {
				t.Fatal("edit did not send an explicit reasoning reset and intentional key replacement by exact ref")
			}
			nextWizardUpdate(t, updates)()
			if w.savedModel != target.Model || w.apiKey != "" || a.Config().ActiveModel != other.Ref() {
				t.Fatal("edit changed the default or did not clean up the credential draft")
			}
			assertNoWizardRequest(t, requests)
		})
	}
}
