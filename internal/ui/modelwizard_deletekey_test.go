package ui

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

// 删除服务商最后一个模型时，才提供「同时删除 API Key」；
// 默认不勾选，留着重装同服务商模型可直接复用。
func TestSettingsDeleteLastModelOffersKeyRemoval(t *testing.T) {
	last := protocol.ConfigModel{Provider: "example-provider", Model: "only-model", HasAPIKey: true}
	other := protocol.ConfigModel{Provider: "openai", Model: "example-model", HasAPIKey: true}

	for _, tc := range []struct {
		name      string
		models    []protocol.ConfigModel
		wantOffer bool
	}{
		{name: "last model of provider", models: []protocol.ConfigModel{last, other}, wantOffer: true},
		{name: "provider has a sibling", models: []protocol.ConfigModel{last, other, {Provider: last.Provider, Model: "sibling", HasAPIKey: true}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := protocol.ConfigParams{Models: tc.models, ActiveModel: other.Ref()}
			a, requests := wizardServer(t, config, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
				return &protocol.ConfigParams{Models: []protocol.ConfigModel{other}, ActiveModel: other.Ref()}, nil
			})
			s := NewSettings(a)
			s.tab = SettingsModels
			updates := make(chan func(), 2)
			s.BindWindow(func(apply func()) { updates <- apply })
			t.Cleanup(s.Close)
			tester := myui.NewTester(s.View, 460, 560)
			tester.SetLocale("en")
			msg := locales.In("en")

			chooseModelAction(t, tester, last.Ref(), msg.ActionDelete())
			if got := tester.HasText(msg.ModelDeleteKey()); got != tc.wantOffer {
				t.Fatalf("key removal offered = %v, want %v: %v", got, tc.wantOffer, tester.Texts())
			}
			workspaceClick(t, tester, msg.ActionDelete())

			req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
			var params struct {
				Action       string `json:"action"`
				DeleteAPIKey bool   `json:"delete_api_key"`
			}
			if err := json.Unmarshal(req.Params, &params); err != nil {
				t.Fatal(err)
			}
			// 默认不勾选：不能顺手删掉用户还要用的密钥。
			if params.DeleteAPIKey {
				t.Fatalf("delete removed the credential without confirmation: %s", req.Params)
			}
			nextWizardUpdate(t, updates)()
		})
	}
}

// 勾选后才发送 delete_api_key。
func TestSettingsDeleteLastModelRemovesKeyWhenChecked(t *testing.T) {
	last := protocol.ConfigModel{Provider: "example-provider", Model: "only-model", HasAPIKey: true}
	config := protocol.ConfigParams{Models: []protocol.ConfigModel{last}, ActiveModel: last.Ref()}
	a, requests := wizardServer(t, config, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		return &protocol.ConfigParams{}, nil
	})
	s := NewSettings(a)
	s.tab = SettingsModels
	updates := make(chan func(), 2)
	s.BindWindow(func(apply func()) { updates <- apply })
	t.Cleanup(s.Close)
	tester := myui.NewTester(s.View, 460, 560)
	tester.SetLocale("en")
	msg := locales.In("en")

	chooseModelAction(t, tester, last.Ref(), msg.ActionDelete())
	workspaceClick(t, tester, msg.ModelDeleteKey())
	workspaceClick(t, tester, msg.ActionDelete())

	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var params struct {
		DeleteAPIKey bool `json:"delete_api_key"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatal(err)
	}
	if !params.DeleteAPIKey {
		t.Fatalf("checked key removal was not sent: %s", req.Params)
	}
	nextWizardUpdate(t, updates)()
}
