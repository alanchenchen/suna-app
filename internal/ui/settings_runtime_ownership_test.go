package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 托管 Runtime 不解释归属；单独安装才说明更新方式。
func TestRuntimeOwnershipOnlyExplainedWhenExternal(t *testing.T) {
	a, _ := connectFake(t)
	msg := locales.In("zh-Hans")
	render := func(info SettingsRuntimeInfo) *ui.Tester {
		s := NewSettings(a)
		s.SetVersionsOptions(SettingsVersionsOptions{
			Runtime: func(_ *protocol.HelloResult, _ locales.Messages) SettingsRuntimeInfo { return info },
		})
		tester := ui.NewTester(func(c *ui.Context) {
			s.runtimeVersionCard(c, LightTheme(), msg)
		}, 460, 160)
		tester.SetLocale("zh-Hans")
		tester.Frame()
		return tester
	}

	managed := render(SettingsRuntimeInfo{Ownership: SettingsRuntimeManaged})
	if managed.HasText(msg.SettingsRuntimeManaged()) {
		t.Fatalf("managed Runtime explained itself: %q", managed.Texts())
	}
	if !managed.HasText(msg.SettingsRuntimeVersion()) {
		t.Fatalf("version label missing: %q", managed.Texts())
	}

	external := render(SettingsRuntimeInfo{Ownership: SettingsRuntimeExternal})
	if !external.HasText(msg.SettingsRuntimeExternal()) {
		t.Fatalf("external Runtime not explained: %q", external.Texts())
	}
}
