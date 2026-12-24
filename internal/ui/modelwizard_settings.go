package ui

import (
	"context"
	"errors"
	"reflect"
	"strconv"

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
	open      bool
	hello     *protocol.HelloResult
	config    *protocol.ConfigParams
	ref       string
	deleteKey bool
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
			// 空状态说清两步关系：用户不知道要先加服务商再加模型。
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				ui.Text(c, msg.ModelNoModels()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
				ui.Text(c, msg.ModelNoModelsHint()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			})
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
	// 每个服务商一张卡片：和关于页的 versionGroup 同一视觉语言，分组边界比裸分隔线清楚。
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Column(c).FillWidth().Padding(10, 4).Radius(10).Background(nrgba(theme.Surface)).Gap(2).Children(func() {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				name := wizardProviderName(group.id)
				ui.Text(c, name).FontSize(metaFontSize).Bold().Grow(1).MinWidth(0).SingleLine().Ellipsis("…").TextColor(nrgba(theme.TextMuted))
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
	})
}

func (s *Settings) modelRow(c *ui.Context, theme Theme, model protocol.ConfigModel, hello *protocol.HelloResult, config *protocol.ConfigParams, pending *modelDeletion, writable, canSet, canOpen bool) {
	msg := locales.In(c.Locale())
	ref := model.Ref()
	active := ref == config.ActiveModel
	ui.Row(c).FillWidth().Gap(8).Padding(4, 6).Radius(7).AlignItems(ui.Center).
		Transition(hoverColorTransition).Children(func() {
		ui.Text(c, model.Model).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(ref).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
		if active {
			// 默认模型用一枚 accent 小点 + 文字，比纯文字更容易一眼找到。
			ui.Box(c).Role(ui.RoleNone).Size(6, 6).Radius(3).Shrink(0).Background(nrgba(theme.Accent))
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
	modalDialog(c, &pending.open, func() {
		ui.Text(c, label).FontSize(bodyFontSize).Bold().TextColor(nrgba(theme.Text))
		ui.Text(c, msg.ModelDeleteConfirm(pending.ref)).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		// 会话不自动切换：批量改 N 个会话要 N 次 RPC，中途失败会留下不一致。
		// 失效的会话下一轮会收到 session_model_unavailable，提示重新选择。
		if used := s.sessionsUsingModel(pending.ref); used > 0 {
			ui.Text(c, msg.ModelDeleteInUse(strconv.Itoa(used))).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		}
		if fallback, active := app.ModelDeletionDefault(pending.config, pending.ref); active {
			ui.Text(c, modelDefaultAfterDelete(msg, fallback)).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		}
		// 仅当这是该服务商最后一个模型时提供：删了密钥，以后加同服务商模型要重填。
		if lastModelOfProvider(pending.config, pending.ref) {
			actionCursor(ui.Checkbox(c, &pending.deleteKey, msg.ModelDeleteKey()), true)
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
					err := s.app.DeleteModel(ctx, proposal.hello, proposal.config, proposal.ref, proposal.deleteKey)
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

// sessionsUsingModel 统计引用该模型的会话数，只读本地 catalog，不发 RPC。
func (s *Settings) sessionsUsingModel(ref string) int {
	sessions := s.app.Sessions()
	if sessions == nil {
		return 0
	}
	count := 0
	for _, info := range sessions.List() {
		if info.ModelRef == ref {
			count++
		}
	}
	return count
}

// lastModelOfProvider 报告 ref 是否是该服务商的最后一个模型。
func lastModelOfProvider(config *protocol.ConfigParams, ref string) bool {
	if config == nil {
		return false
	}
	for _, model := range config.Models {
		if model.Ref() != ref && model.Provider == providerOfRef(config, ref) {
			return false
		}
	}
	return true
}

func providerOfRef(config *protocol.ConfigParams, ref string) string {
	if model, ok := app.ModelByRef(config, ref); ok {
		return model.Provider
	}
	return ""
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
