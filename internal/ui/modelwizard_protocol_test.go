package ui

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

// 同一服务商下每个模型可能用不同接口，所以编辑页必须能改协议。
// 换到非 anthropic 接口时要显式清空 auth_mode，否则 Runtime 拒绝整个配置。
func TestModelWizardEditsProtocolAndClearsAuthMode(t *testing.T) {
	target := protocol.ConfigModel{
		Provider: "example-provider", Model: "example-model", Protocol: "anthropic",
		AuthMode: "bearer", BaseURL: "https://api.example.com", ContextWindow: 16000,
		MaxOutputTokens: 2000, HasAPIKey: true,
	}
	base := protocol.ConfigParams{Models: []protocol.ConfigModel{target}, ActiveModel: target.Ref()}
	a, requests := wizardServer(t, base, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		changed := target
		changed.Protocol = "openai_chat"
		changed.AuthMode = ""
		return &protocol.ConfigParams{Models: []protocol.ConfigModel{changed}, ActiveModel: changed.Ref()}, nil
	})
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: target.Ref()}))
	tester := myui.NewTester(w.View, 480, 600)
	tester.SetLocale("en")
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()

	// 协议是下拉，不再是只读文本。
	openProtocolMenu(t, tester, locales.In("en"))
	chooseWizardMenuItem(t, tester, modelInterfaceLabel(locales.In("en"), "openai_chat"))
	tester.Frame()

	workspaceClick(t, tester, locales.ModelSave())
	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var params struct {
		Action   string                     `json:"action"`
		ModelRef string                     `json:"model_ref"`
		Model    map[string]json.RawMessage `json:"model"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatal(err)
	}
	if params.Action != "upsert_model" || params.ModelRef != target.Ref() {
		t.Fatalf("wrong action or ref: %s", req.Params)
	}
	if got := string(params.Model["protocol"]); got != `"openai_chat"` {
		t.Fatalf("protocol not sent: %s", req.Params)
	}
	// 空串或 default 都能恢复默认；新协议约定显式发送 default，旧 Runtime 也接受。
	if got, ok := params.Model["auth_mode"]; !ok || (string(got) != `""` && string(got) != `"default"`) {
		t.Fatalf("auth_mode not explicitly cleared: %s", req.Params)
	}
	nextWizardUpdate(t, updates)()
	if w.err != "" || w.savedModel != target.Model {
		t.Fatalf("protocol edit failed: %v", w.err)
	}
}

// openProtocolMenu 点开接口类型下拉：按钮本身带 RoleMenuButton，不是纯文本。
func openProtocolMenu(t *testing.T, tester *myui.Tester, msg locales.Messages) {
	t.Helper()
	control := decisionAccess(t, tester, myui.RoleMenuButton, msg.ModelProtocol()).Bounds
	tester.ClickAt(control.X+control.W/2, control.Y+control.H/2)
}

// 换成 anthropic 时不能清空 auth_mode：那是它唯一支持的认证方式。
func TestModelWizardKeepsAuthModeWhenSwitchingToAnthropic(t *testing.T) {
	target := protocol.ConfigModel{
		Provider: "example-provider", Model: "example-model", Protocol: "openai_chat",
		BaseURL: "https://api.example.com", ContextWindow: 16000, MaxOutputTokens: 2000, HasAPIKey: true,
	}
	base := protocol.ConfigParams{Models: []protocol.ConfigModel{target}, ActiveModel: target.Ref()}
	a, requests := wizardServer(t, base, nil, func(wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		changed := target
		changed.Protocol = "anthropic"
		return &protocol.ConfigParams{Models: []protocol.ConfigModel{changed}, ActiveModel: changed.Ref()}, nil
	})
	w, updates := bindTestWizard(t, NewModelWizardWithIntent(a, ModelWizardIntent{EditRef: target.Ref()}))
	tester := myui.NewTester(w.View, 480, 600)
	tester.SetLocale("en")
	nextWizardRequest(t, requests, protocol.MethodConfigGet)
	nextWizardUpdate(t, updates)()
	tester.Frame()

	openProtocolMenu(t, tester, locales.In("en"))
	chooseWizardMenuItem(t, tester, modelInterfaceLabel(locales.In("en"), "anthropic"))
	tester.Frame()
	workspaceClick(t, tester, locales.ModelSave())

	req := nextWizardRequest(t, requests, protocol.MethodConfigSet)
	var params struct {
		Model map[string]json.RawMessage `json:"model"`
	}
	if err := json.Unmarshal(req.Params, &params); err != nil {
		t.Fatal(err)
	}
	if _, ok := params.Model["auth_mode"]; ok {
		t.Fatalf("auth_mode sent while switching to anthropic: %s", req.Params)
	}
	nextWizardUpdate(t, updates)()
}
