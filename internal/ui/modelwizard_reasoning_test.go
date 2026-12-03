package ui

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestReasoningPickerOffersOnlyInterfacePresets(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct {
		protocol, group, effort, wire string
		groups                        []string
	}{
		{"openai_chat", "GPT", "high", `{"reasoning_effort":"high"}`, []string{"GPT", "DeepSeek V4"}},
		{"openai_chat", "DeepSeek V4", "max", `{"reasoning_effort":"max","thinking":{"type":"enabled"}}`, []string{"GPT", "DeepSeek V4"}},
		{"openai_responses", "GPT", "high", `{"reasoning":{"effort":"high","summary":"auto"}}`, []string{"GPT"}},
		{"anthropic", "Claude", "medium", `{"output_config":{"effort":"medium"},"thinking":{"display":"summarized","type":"adaptive"}}`, []string{"Claude"}},
		{"anthropic", "Claude", "none", `{"thinking":{"type":"disabled"}}`, []string{"Claude"}},
		{"unknown", "", "", "", nil},
	} {
		t.Run(tc.protocol+"/"+tc.group+"/"+tc.effort, func(t *testing.T) {
			w := ModelWizard{theme: LightTheme(), protocol: tc.protocol}
			tt := ui.NewTester(w.reasoningPicker, 440, 520)
			tt.SetLocale("en")
			workspaceClick(t, tt, msg.ModelReasoningDefault())
			items := tt.Menu()
			for _, group := range []string{"GPT", "DeepSeek V4", "Claude"} {
				if got, want := slices.Contains(items, group), slices.Contains(tc.groups, group); got != want {
					t.Fatalf("unexpected %s group in %v", group, items)
				}
				if slices.Contains(tc.groups, group) && slices.Contains(items[slices.Index(items, group)+1:], group) {
					t.Fatalf("duplicate %s group in %v", group, items)
				}
			}
			if slices.Contains(items, reasoningPresetLabel(msg, "DeepSeek V4", "low")) || !slices.Contains(items, msg.ModelReasoningCustom()) {
				t.Fatalf("unexpected preset choices: %v", items)
			}
			if tc.group == "" {
				return
			}
			label := reasoningPresetLabel(msg, tc.group, tc.effort)
			chooseWizardMenuItem(t, tt, label)
			params, ok := w.reasoning.params(tc.protocol)
			wire, err := json.Marshal(params)
			if !ok || err != nil || string(wire) != tc.wire {
				t.Fatalf("mapped preset = %s, want %s", wire, tc.wire)
			}
			workspaceText(t, tt, label)
			if full, badge := reasoningPresentation(msg, tc.protocol, params); full != label || badge == "" {
				t.Fatalf("saved preset presentation = %q / %q", full, badge)
			}
		})
	}
}

func TestModelWizardReasoningPreservesOrWritesExplicitChanges(t *testing.T) {
	msg := locales.In("en")
	model := protocol.ConfigModel{Provider: "example-provider", Model: "example-model", Protocol: "openai_responses", HasAPIKey: true,
		ContextWindow: 16000, MaxOutputTokens: 1000, Reasoning: map[string]any{"extra_setting": true}}
	for _, tc := range []struct {
		name, wantPatch string
		update          func(*testing.T, *ui.Tester, *ModelWizard)
		result          map[string]any
	}{
		{"untouched", `{"max_output_tokens":2000}`, nil, model.Reasoning},
		{"custom", `{"max_output_tokens":2000,"reasoning":{"effort_extension":"test","nested":{"budget":123}}}`,
			func(t *testing.T, tt *ui.Tester, w *ModelWizard) {
				workspaceClick(t, tt, msg.ModelReasoningCustomShort())
				chooseWizardMenuItem(t, tt, msg.ModelReasoningCustom())
				var original map[string]any
				if err := json.Unmarshal([]byte(w.reasoning.custom), &original); err != nil || !reflect.DeepEqual(original, model.Reasoning) {
					t.Fatalf("custom editor did not open with the saved object: %q", w.reasoning.custom)
				}
				field := decisionAccess(t, tt, ui.RoleTextField, msg.ModelReasoningCustomShort()).Bounds
				tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(`null`)
				workspaceClick(t, tt, msg.ModelSave())
				workspaceText(t, tt, msg.ModelReasoningJSONInvalid())
				if w.busy != "" {
					t.Fatal("invalid JSON started a save")
				}
				tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
				tt.Key(ui.Cmd, ui.KeyA)
				tt.Type(`{"effort_extension":"test","nested":{"budget":123}}`)
				if tt.HasText(msg.ModelReasoningJSONInvalid()) {
					t.Fatal("the inline error remains after correcting the object")
				}
			}, map[string]any{"effort_extension": "test", "nested": map[string]any{"budget": float64(123)}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := protocol.ConfigParams{Models: []protocol.ConfigModel{model}}
			a, requests := wizardServer(t, before, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				updated := model
				updated.MaxOutputTokens, updated.Reasoning = 2000, tc.result
				return &protocol.ConfigParams{Models: []protocol.ConfigModel{updated}}, nil
			})
			w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: model.Ref()}))
			tt := ui.NewTester(w.View, 480, 700)
			tt.SetLocale("en")
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tt.Frame()
			workspaceText(t, tt, msg.ModelReasoningCustomShort())
			if tt.HasText(msg.ModelReasoningJSONHint()) || tt.HasText(model.Protocol) {
				t.Fatal("the editor or raw interface name appears before selection")
			}
			if tc.update != nil {
				tc.update(t, tt, w)
				workspaceNoRequest(t, requests)
			}
			w.maxOutput = "2000"
			workspaceClick(t, tt, msg.ModelSave())
			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			var patch struct {
				Model json.RawMessage `json:"model"`
			}
			if json.Unmarshal(req.Params, &patch) != nil || string(patch.Model) != tc.wantPatch {
				t.Fatalf("wrong model patch: %s", patch.Model)
			}
			nextWizardUpdate(t, updates)()
			if w.savedModel != model.Model || w.err != "" {
				t.Fatalf("save did not complete: %s", w.err)
			}
		})
	}
}

func TestChatModelShowsReasoningWithoutAddingAnAction(t *testing.T) {
	a, server := connectFake(t)
	msg := locales.In("zh-Hans")
	model := protocol.ConfigModel{Provider: "example-provider", Model: "example-model", Protocol: "openai_responses"}
	config := func(reasoning map[string]any) {
		m := model
		m.Reasoning = reasoning
		a.SetConfigForTest(&protocol.ConfigParams{Models: []protocol.ConfigModel{m}, ActiveModel: m.Ref()})
	}
	config(nil)
	screen := NewScreen(a, LightTheme())
	tt := ui.NewTester(screen.View, 720, 860)
	tt.SetLocale("zh-Hans")
	workspaceText(t, tt, model.Model)
	if tt.HasText(msg.ModelReasoningDefault()) {
		t.Fatal("model default does not need a visible badge")
	}
	config(map[string]any{"reasoning": map[string]any{"effort": "high", "summary": "auto"}})
	tt.Frame()
	workspaceText(t, tt, model.Model+" · "+msg.ModelReasoningStrength(msg.ModelReasoningHigh()))
	workspaceClick(t, tt, model.Model)
	for _, item := range tt.Menu() {
		if strings.Contains(item, "GPT") || strings.Contains(item, msg.ModelReasoningCustomShort()) {
			t.Fatalf("chat menu offered a reasoning edit: %q", item)
		}
	}
	tt.CloseMenu()
	config(map[string]any{"reasoning": map[string]any{"effort": "high", "summary": "auto", "extra": true}})
	tt.Frame()
	workspaceText(t, tt, model.Model+" · "+msg.ModelReasoningBadgeCustom())
	if slices.Contains(server.Calls(), protocol.MethodConfigSet) {
		t.Fatal("reading model settings wrote them back")
	}
}
