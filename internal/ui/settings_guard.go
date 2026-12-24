package ui

import (
	"context"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

type guardProposal struct {
	open     bool
	hello    *protocol.HelloResult
	from, to string
}

func (s *Settings) guardField(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	msg, hello := locales.In(c.Locale()), s.app.Hello()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		if hello == nil || config == nil || !hello.Catalog.HasMethod(protocol.MethodConfigGet) {
			ui.Text(c, msg.SettingsGuardMode()).Role(ui.RoleHeading).FontSize(bodyFontSize).Bold().TextColor(nrgba(theme.Text))
			ui.Text(c, msg.SettingsGuardUnavailable()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			return
		}
		canSet := hello.Catalog.HasMethod(protocol.MethodConfigSet) && !s.busy && s.update != nil && !s.workspace.picking && !s.closed
		current := config.GuardMode
		if current == "" {
			current = "smart"
		}
		label, detail := guardCopy(msg, current)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Text(c, msg.SettingsGuardMode()).Role(ui.RoleHeading).FontSize(bodyFontSize).Bold().TextColor(nrgba(theme.Text)).Grow(1).MinWidth(0)
			button := dropdownAction(c, theme, label, canSet, theme.Text).Background(nrgba(theme.Surface))
			button.PopoverMenuButton(func(m *ui.Menu) {
				for _, mode := range []string{"readonly", "ask", "smart", "auto"} {
					name, _ := guardCopy(msg, mode)
					if m.Item(name).Radio(current == mode).Disabled(!canSet || current == mode).Chosen() {
						s.guard = guardProposal{open: true, hello: hello, from: config.GuardMode, to: mode}
					}
				}
			})
		})
		if detail != "" {
			ui.Text(c, detail).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
		ui.Text(c, msg.SettingsGuardShared()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		if !hello.Catalog.HasMethod(protocol.MethodConfigSet) {
			ui.Text(c, msg.SettingsGuardUnavailable()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
	})
}

func guardCopy(msg locales.Messages, mode string) (label, description string) {
	switch mode {
	case "readonly":
		return msg.SettingsGuardReadonly(), msg.SettingsGuardReadonlyDescription()
	case "ask":
		return msg.SettingsGuardAsk(), msg.SettingsGuardAskDescription()
	case "auto":
		return msg.SettingsGuardAuto(), msg.SettingsGuardAutoDescription()
	case "", "smart":
		return msg.SettingsGuardSmart(), msg.SettingsGuardSmartDescription()
	default:
		return mode, ""
	}
}

func (s *Settings) guardProposalValid(config *protocol.ConfigParams) bool {
	p := s.guard
	return p.open && !s.closed && !s.busy && s.update != nil && s.app.Status() == app.StatusReady && p.hello != nil && s.app.Hello() == p.hello && config != nil && config.GuardMode == p.from
}

func (s *Settings) invalidateGuardProposal(config *protocol.ConfigParams) {
	if s.guard.open && !s.guardProposalValid(config) {
		s.guard = guardProposal{}
		s.err = locales.SettingsGuardStale()
	}
}

func (s *Settings) confirmGuard(c *ui.Context, theme Theme) {
	p := &s.guard
	if !p.open {
		return
	}
	msg := locales.In(c.Locale())
	from, _ := guardCopy(msg, p.from)
	to, description := guardCopy(msg, p.to)
	modalDialog(c, &p.open, func() {
		ui.Text(c, msg.SettingsGuardConfirm()).Width(340).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, from+" → "+to).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, description).Width(340).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			actionCursor(ui.Button(c, msg.ActionCancel()).AutoFocus(), true).OnClick(func() { s.guard = guardProposal{} })
			actionCursor(ui.PrimaryButton(c, msg.ActionContinue()), true).OnClick(func() {
				if !s.guardProposalValid(s.app.Config()) {
					s.invalidateGuardProposal(s.app.Config())
					return
				}
				proposal := s.guard
				s.guard = guardProposal{}
				s.request(func(ctx context.Context) error {
					return s.app.SetGuardMode(ctx, proposal.hello, proposal.from, proposal.to)
				})
			})
		})
	}).Label(msg.SettingsGuardMode())
}
