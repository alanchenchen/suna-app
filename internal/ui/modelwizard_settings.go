package ui

import (
	"context"
	"errors"
	"reflect"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

type modelProviderGroup struct {
	id     string
	models []protocol.ConfigModel
}

// groupModels 保持 Runtime 的顺序；发现使用该服务商在配置中的第一条记录。
func groupModels(models []protocol.ConfigModel) []modelProviderGroup {
	groups := make([]modelProviderGroup, 0)
	indices := make(map[string]int)
	for _, model := range models {
		i, exists := indices[model.Provider]
		if !exists {
			i = len(groups)
			indices[model.Provider] = i
			groups = append(groups, modelProviderGroup{id: model.Provider})
		}
		groups[i].models = append(groups[i].models, model)
	}
	return groups
}

type modelDeletion struct {
	open   bool
	hello  *protocol.HelloResult
	config *protocol.ConfigParams
	ref    string
}

func (s *Settings) models(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	msg := locales.In(c.Locale())
	hello := s.app.Hello()
	body := ui.Column(c).FillWidth().Gap(14)
	pending := ui.Local(body, "delete-model", func() modelDeletion { return modelDeletion{} })
	if pending.open && !s.modelDeletionValid(*pending) {
		*pending = modelDeletion{}
		s.err = locales.ModelConfigChanged()
	}
	body.Children(func() {
		if status := s.configUnavailable(); status != "" {
			ui.Text(c, status).FillWidth().TextColor(nrgba(theme.TextMuted))
			return
		}
		if hello == nil || !hello.Catalog.HasMethod(protocol.MethodConfigGet) || config == nil {
			ui.Text(c, msg.ModelConfigUnsupported()).FillWidth().TextColor(nrgba(theme.TextMuted))
			return
		}
		writable := hello.Catalog.HasMethod(protocol.MethodConfigSet)
		canSet := writable && !s.busy && !s.closed
		canOpen := canSet && openModelWizardWithIntent != nil
		if len(config.Models) == 0 {
			ui.Text(c, msg.ModelNoModels()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		}
		if !writable {
			ui.Text(c, msg.ModelConfigUnsupported()).FillWidth().TextColor(nrgba(theme.TextMuted))
		} else {
			actionCursor(ui.PrimaryButton(c, msg.ModelAddProvider()).Disabled(!canOpen), canOpen).OnClick(func() {
				s.openModelsWizard(hello, ModelWizardIntent{NewProvider: true})
			})
		}
		for _, group := range groupModels(config.Models) {
			s.modelGroup(c.Key(group.id), theme, hello, group, config, pending, writable, canSet, canOpen)
		}
	})
	s.confirmModelDeletion(c, theme, pending)
}

func (s *Settings) modelGroup(c *ui.Context, theme Theme, hello *protocol.HelloResult, group modelProviderGroup, config *protocol.ConfigParams, pending *modelDeletion, writable, canSet, canOpen bool) {
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Divider(c)
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			name := wizardProviderName(group.id)
			ui.Text(c, name).FontSize(bodyFontSize).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…").TextColor(nrgba(theme.Text))
			if writable && group.id != "" {
				label := msg.ModelAddForProvider(name)
				quietTextAction(c, theme, msg.ModelAdd(), canOpen).Label(label).Tooltip(label).OnClick(func() {
					s.openModelsWizard(hello, ModelWizardIntent{Provider: group.id})
				})
			}
		})
		for _, model := range group.models {
			s.modelRow(c.Key(model.Ref()), theme, model, hello, config, pending, writable, canSet, canOpen)
		}
	})
}

func (s *Settings) modelRow(c *ui.Context, theme Theme, model protocol.ConfigModel, hello *protocol.HelloResult, config *protocol.ConfigParams, pending *modelDeletion, writable, canSet, canOpen bool) {
	msg := locales.In(c.Locale())
	ref := model.Ref()
	active := ref == config.ActiveModel
	ui.Row(c).FillWidth().Gap(8).Padding(2, 4).AlignItems(ui.Center).Children(func() {
		ui.Text(c, model.Model).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(ref).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
		if active {
			ui.Text(c, msg.ModelDefault()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
		if !writable {
			return
		}
		canMutate := canSet && s.update != nil
		quietGlyphAction(c, theme, "⋯", msg.ModelActions(ref), canOpen || canMutate).PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(msg.ModelEdit()).Disabled(!canOpen).Chosen() {
				s.openModelsWizard(hello, ModelWizardIntent{EditRef: ref})
			}
			if !active && m.Item(msg.ModelSetDefault()).Disabled(!canMutate).Chosen() {
				s.activateModel(hello, ref)
			}
			m.Separator()
			if m.Item(msg.ActionDelete()).Danger().Disabled(!canMutate).Chosen() {
				proposal := modelDeletion{open: true, hello: hello, config: config, ref: ref}
				if s.modelDeletionValid(proposal) {
					s.err = ""
					*pending = proposal
				} else {
					s.err = locales.ModelConfigChanged()
				}
			}
		})
	})
}

func (s *Settings) modelDeletionValid(p modelDeletion) bool {
	if !p.open || s.closed || s.busy || s.update == nil || s.configUnavailable() != "" || p.hello != s.app.Hello() {
		return false
	}
	current := s.app.Config()
	before, had := app.ModelByRef(p.config, p.ref)
	after, has := app.ModelByRef(current, p.ref)
	nextBefore, defaultBefore := app.ModelDeletionDefault(p.config, p.ref)
	nextAfter, defaultAfter := app.ModelDeletionDefault(current, p.ref)
	return had && has && reflect.DeepEqual(before, after) && nextBefore == nextAfter && defaultBefore == defaultAfter
}

func (s *Settings) confirmModelDeletion(c *ui.Context, theme Theme, pending *modelDeletion) {
	if !pending.open {
		return
	}
	msg := locales.In(c.Locale())
	label := msg.ModelDelete()
	ui.Modal(c, &pending.open, func() {
		ui.Text(c, label).FontSize(bodyFontSize).Bold().TextColor(nrgba(theme.Text))
		ui.Text(c, msg.ModelDeleteConfirm(pending.ref)).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		if fallback, active := app.ModelDeletionDefault(pending.config, pending.ref); active {
			ui.Text(c, modelDefaultAfterDelete(msg, fallback)).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			actionCursor(ui.Button(c, msg.ActionCancel()).AutoFocus(), true).OnClick(func() { *pending = modelDeletion{} })
			actionCursor(ui.PrimaryButton(c, msg.ActionDelete()).Background(nrgba(theme.Danger)), true).OnClick(func() {
				proposal := *pending
				*pending = modelDeletion{}
				if !s.modelDeletionValid(proposal) {
					s.err = locales.ModelConfigChanged()
					return
				}
				s.run(func(ctx context.Context) func() {
					err := s.app.DeleteModel(ctx, proposal.hello, proposal.config, proposal.ref)
					return func() {
						if errors.Is(err, app.ErrModelConfigChanged) {
							s.err = locales.ModelConfigChanged()
						} else if err != nil {
							s.err = err.Error()
						} else {
							s.saved = true
						}
					}
				})
			})
		})
	}).Label(label)
	if !pending.open {
		*pending = modelDeletion{}
	}
}

func (s *Settings) openModelsWizard(hello *protocol.HelloResult, intent ModelWizardIntent) {
	if s.closed || s.busy || hello != s.app.Hello() || s.configUnavailable() != "" || openModelWizardWithIntent == nil {
		return
	}
	s.err = ""
	openModelWizardWithIntent(s.app, intent)
}

func (s *Settings) activateModel(hello *protocol.HelloResult, ref string) {
	if hello != s.app.Hello() || s.configUnavailable() != "" {
		return
	}
	s.request(func(ctx context.Context) error { return s.app.SetActiveModel(ctx, hello, ref) })
}
