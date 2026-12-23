package ui

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestModelWizardSubtaskSettingsPatch(t *testing.T) {
	msg := locales.In("en")
	before := protocol.ConfigModel{Provider: "example-provider", Model: "example-model", HasAPIKey: true,
		ContextWindow: 16000, MaxOutputTokens: 1000, Strengths: []string{"summaries"}, SubtaskFor: []string{"other/**"}}
	for _, tc := range []struct {
		name, input string
		all         bool
		want        []string
	}{
		{"replace", "example-provider/**， other/**, example-provider/**", false, []string{"example-provider/**", "other/**"}},
		{"clear by choosing all", "", true, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			updated := before
			updated.SubtaskFor, updated.Strengths = tc.want, nil
			a, requests := wizardServer(t, protocol.ConfigParams{Models: []protocol.ConfigModel{before}}, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				return &protocol.ConfigParams{Models: []protocol.ConfigModel{updated}}, nil
			})
			w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: before.Ref()}))
			tt := ui.NewTester(w.View, 480, 760)
			tt.SetLocale("en")
			nextWizardRequest(t, requests, protocol.MethodConfigGet)
			nextWizardUpdate(t, updates)()
			tt.Frame()
			if tt.HasText(msg.ModelStrengths()) {
				t.Fatal("advanced settings do not start collapsed")
			}
			workspaceClick(t, tt, msg.ModelSubtaskUse())
			// 折叠面板有 200ms 展开动画，等它展开完再操作内部控件。
			tt.Advance(250 * time.Millisecond)
			workspaceText(t, tt, msg.ModelSubtaskSelected())
			if tc.all {
				workspaceClick(t, tt, msg.ModelSubtaskSelected())
				chooseWizardMenuItem(t, tt, msg.ModelSubtaskAll())
			} else {
				w.subtask.patterns = ""
				w.save()
				if w.err != msg.ModelSubtaskPatternsRequired() {
					t.Fatal("an empty restriction must not silently make the model available to all")
				}
				assertNoWizardRequest(t, requests)
				w.subtask.patterns = tc.input
			}
			w.subtask.strengths = ""
			w.save()
			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			var body struct {
				Ref   string                     `json:"model_ref"`
				Model map[string]json.RawMessage `json:"model"`
			}
			var patterns []string
			if json.Unmarshal(req.Params, &body) != nil || body.Ref != before.Ref() || len(body.Model) != 2 ||
				string(body.Model["strengths"]) != "[]" || json.Unmarshal(body.Model["subtask_for"], &patterns) != nil || patterns == nil || !slices.Equal(patterns, tc.want) {
				t.Fatalf("unexpected model patch: %s", req.Params)
			}
			nextWizardUpdate(t, updates)()
			if w.savedModel != before.Model || w.err != "" {
				t.Fatalf("save not confirmed: %q %q", w.savedModel, w.err)
			}
		})
	}
}
