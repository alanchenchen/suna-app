package ui

import (
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// authModeOptions 按 runtime.hello 的 catalog 决定可选的认证方式。
//
// 只有 Anthropic 接口支持 auth_mode；旧 Runtime 不发这两个 feature，
// 就不展示这一项，而不是展示一个存不进去的选择。
func (w *ModelWizard) authModeOptions() []string {
	if w.hello == nil || w.protocol != protocolAnthropic {
		return nil
	}
	options := []string{""}
	if w.hello.Catalog.HasFeature(protocol.FeatureModelAuthModeBearer) {
		options = append(options, "bearer")
	}
	if w.hello.Catalog.HasFeature(protocol.FeatureModelAuthModeBoth) {
		options = append(options, "both")
	}
	if len(options) == 1 {
		return nil
	}
	return options
}

func authModeLabel(msg locales.Messages, mode string) string {
	switch mode {
	case "bearer":
		return msg.ModelAuthModeBearer()
	case "both":
		return msg.ModelAuthModeBoth()
	default:
		return msg.ModelAuthModeDefault()
	}
}

func (w *ModelWizard) authModePicker(c *ui.Context) {
	options := w.authModeOptions()
	if len(options) == 0 {
		return
	}
	msg := locales.In(c.Locale())
	ui.Text(c, msg.ModelAuthMode())
	dropdownAction(c, w.theme, authModeLabel(msg, w.authMode), true, w.theme.Text).
		Label(msg.ModelAuthMode()).FillWidth().Justify(ui.SpaceBetween).
		Background(nrgba(w.theme.Surface)).PopoverMenuButton(func(m *ui.Menu) {
		for _, mode := range options {
			if m.Item(authModeLabel(msg, mode)).ID(mode).Radio(mode == w.authMode).Chosen() && mode != w.authMode {
				w.authMode = mode
			}
		}
	})
	w.message(c, msg.ModelAuthModeHint(), false)
}
