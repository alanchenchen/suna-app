package ui

import (
	"context"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

type wizardProvider struct {
	name, id, protocol, baseURL string
}

var wizardProviders = []wizardProvider{
	{name: "OpenAI", id: "openai", protocol: "openai_responses", baseURL: "https://api.openai.com/v1"},
	{name: "Anthropic", id: "anthropic", protocol: "anthropic", baseURL: "https://api.anthropic.com"},
	{id: "custom", protocol: "openai_chat"},
}

var wizardProtocols = []string{"openai_chat", "openai_responses", "anthropic"}

// 只有 anthropic 支持 auth_mode；换到其他接口时显式恢复协议默认。
// 旧 Runtime 的 upsert_model 也接受 "default" 并归一为空串。
const (
	protocolAnthropic = "anthropic"
	authModeDefault   = "default"
)

// ModelWizardIntent 选择一个设置入口：已有服务商新增模型、新增服务商或按完整 ref 编辑。
// 零值保留聊天和首次设置的通用入口。
type ModelWizardIntent struct {
	Provider    string
	NewProvider bool
	EditRef     string
}

// ModelWizard 是模型添加向导：选择服务商、配置凭据、选择或输入模型。
// 所有字段都由 UI 线程读写。后台任务只使用提交时捕获的参数和配置快照。
type ModelWizard struct {
	app     *app.App
	theme   Theme
	step    int
	intent  ModelWizardIntent
	started bool
	hello   *protocol.HelloResult

	update       func(func())
	close        func()
	cancel       context.CancelFunc
	closed       bool
	busy         string
	err          string
	savedModel   string
	lastToastErr string

	config             *protocol.ConfigParams
	discoverySupported bool
	provider           wizardProvider
	providerID         string
	credentialProvider string
	baseURL            string
	protocol           string
	// authMode 只在 anthropic 接口上可选：空串表示协议默认（只发 X-Api-Key）。
	authMode      string
	apiKey        string
	modelID       string
	contextWindow string
	maxOutput     string
	// temperature 为空表示不发送该字段，由 Runtime 决定默认值。
	temperature      string
	reasoning        reasoningDraft
	makeDefault      bool
	discovered       []string
	discoveryMessage string
	discoveryFailed  bool
	discoveryStarted bool
	discovering      bool
	subtask          modelSubtaskFields
	directModel      bool
	editing          protocol.ConfigModel
}

func NewModelWizard(a *app.App) *ModelWizard {
	return NewModelWizardWithIntent(a, ModelWizardIntent{})
}

func NewModelWizardWithIntent(a *app.App, intent ModelWizardIntent) *ModelWizard {
	return &ModelWizard{app: a, theme: LightTheme(), intent: intent}
}

func (w *ModelWizard) Title() string {
	if w.intent.EditRef != "" {
		return locales.ModelEdit()
	}
	if w.intent.NewProvider {
		return locales.ModelAddProvider()
	}
	return locales.ModelAdd()
}

// BindWindow 将任务结果送回本窗口的 UI 线程。
func (w *ModelWizard) BindWindow(theme Theme, update func(func()), close func()) {
	w.theme, w.update, w.close = theme, update, close
}

func (w *ModelWizard) SetTheme(theme Theme) { w.theme = theme }

// Close 清理向导状态并取消仍在等待的 RPC。取消不撤销 Runtime 已提交的保存。
func (w *ModelWizard) Close() {
	w.closed = true
	w.apiKey = ""
	w.reasoning = reasoningDraft{}
	if w.cancel != nil {
		w.cancel()
		w.cancel = nil
	}
}

func (w *ModelWizard) View(c *ui.Context) {
	locked := w.intent.Provider != "" || w.intent.EditRef != ""
	if locked && !w.started && w.update != nil && !w.closed {
		w.startLockedIntent()
	}
	c.SetTheme(mygoTheme(w.theme))
	ui.Column(c).Fill().Background(nrgba(w.theme.Background)).Padding(20).Gap(12).Children(func() {
		if w.savedModel != "" {
			w.heading(c, locales.ModelSaved())
			ui.Text(c, w.savedModel).FillWidth()
			if actionCursor(ui.PrimaryButton(c, locales.ActionDone()).Disabled(w.close == nil), w.close != nil).Clicked() {
				w.close()
			}
			return
		}
		if w.busy != "" && !w.discovering {
			w.heading(c, w.Title())
			w.message(c, w.busy, false)
			if w.busy != locales.ModelSaving() {
				w.backOrCancel(c, false, 0)
			}
			return
		}
		if w.step == 0 && locked {
			w.heading(c, w.Title())
			ui.Row(c).Gap(8).Children(func() {
				w.backOrCancel(c, false, 0)
				if quietTextAction(c, w.theme, locales.ActionRetry(), true).Clicked() {
					w.startLockedIntent()
				}
			})
			return
		}
		switch w.step {
		case 0:
			w.pickProvider(c)
		case 1:
			w.enterKey(c)
		case 2:
			w.pickModel(c)
		}
	})
	feedback := w.err
	if feedback == "" && w.discoveryFailed {
		feedback = w.discoveryMessage
	}
	if feedback != w.lastToastErr {
		w.lastToastErr = feedback
		if feedback == "" {
			c.CloseToast("model-wizard-error")
		} else {
			c.AddToast(settingsToast("model-wizard-error", feedback, "error"))
		}
	}
	topToasts(c, w.theme, 12)
}

func (w *ModelWizard) heading(c *ui.Context, title string) {
	ui.Text(c, title).FontSize(17).Bold().TextColor(nrgba(w.theme.Text))
}

func (w *ModelWizard) message(c *ui.Context, message string, isError bool) {
	if message == "" {
		return
	}
	color := w.theme.TextMuted
	if isError {
		color = w.theme.Danger
	}
	ui.Text(c, message).FillWidth().FontSize(metaFontSize).TextColor(nrgba(color))
}

func wizardProviderName(id string) string {
	for _, provider := range wizardProviders {
		if provider.id == id && provider.name != "" {
			return provider.name
		}
	}
	return id
}

func (w *ModelWizard) pickProvider(c *ui.Context) {
	w.heading(c, w.Title())
	w.message(c, locales.ModelPickProvider(), false)
	config := w.app.Config()
	if config != nil && !w.intent.NewProvider {
		for _, group := range groupModels(config.Models) {
			id := group.id
			if id != "" && quietTextAction(c.Key(id), w.theme, wizardProviderName(id), true).AlignSelf(ui.Start).Clicked() {
				w.selectProvider(wizardProvider{id: id, name: wizardProviderName(id)})
			}
		}
	}
	for _, provider := range wizardProviders {
		name := provider.name
		if name == "" {
			name = locales.ModelCustom()
		}
		_, saved := app.FirstProviderModel(config, provider.id)
		if saved && provider.id != "custom" {
			continue
		}
		if quietTextAction(c, w.theme, name, true).AlignSelf(ui.Start).Clicked() {
			w.selectProvider(provider)
		}
	}
	w.backOrCancel(c, false, 0)
}

func (w *ModelWizard) startLockedIntent() {
	w.started = true
	if w.intent.EditRef != "" {
		w.loadConfig(func(config *protocol.ConfigParams) {
			model, found := app.ModelByRef(config, w.intent.EditRef)
			if !found {
				w.err = locales.ModelConfigChanged()
				return
			}
			w.editing, w.step = model, 2
			w.subtask = modelSubtaskFrom(model)
			w.providerID, w.modelID, w.protocol, w.baseURL = model.Provider, model.Model, model.Protocol, model.BaseURL
			w.contextWindow, w.maxOutput = strconv.Itoa(model.ContextWindow), strconv.Itoa(model.MaxOutputTokens)
			w.temperature = formatTemperature(model.Temperature)
			w.authMode = model.AuthMode
		})
		return
	}
	w.selectProvider(wizardProvider{id: w.intent.Provider, name: wizardProviderName(w.intent.Provider)})
}

func (w *ModelWizard) loadConfig(apply func(*protocol.ConfigParams)) {
	hello := w.app.Hello()
	if hello == nil {
		w.err = locales.ModelConfigDisconnected()
		return
	}
	if !hello.Catalog.HasMethod(protocol.MethodConfigGet) || !hello.Catalog.HasMethod(protocol.MethodConfigSet) {
		w.err = locales.ModelConfigUnsupported()
		return
	}
	a := w.app
	w.run(locales.SettingsLoading(), func(ctx context.Context) func() {
		err := a.LoadConfig(ctx, hello)
		config := a.Config()
		return func() {
			if err != nil {
				w.err = locales.ModelConfigError() + err.Error()
				return
			}
			if a.Hello() != hello || config == nil {
				w.err = locales.ModelConfigChanged()
				return
			}
			w.hello, w.config = hello, config
			w.discoverySupported = app.SupportsModelDiscovery(hello.Catalog)
			apply(config)
		}
	})
}

func (w *ModelWizard) selectProvider(provider wizardProvider) {
	w.loadConfig(func(config *protocol.ConfigParams) {
		id := provider.id
		if provider.name == "" && id == "custom" {
			id = "" // Custom 是模板，不是一个已经配置的服务商 ID。
		}
		saved, exists := app.FirstProviderModel(config, id)
		if w.intent.Provider != "" && !exists {
			w.err = locales.ModelConfigChanged()
			return
		}
		if w.intent.NewProvider && exists {
			w.err = locales.ModelProviderAlreadyConfigured()
			return
		}
		w.provider, w.providerID, w.protocol, w.baseURL = provider, id, provider.protocol, provider.baseURL
		w.credentialProvider = id
		w.apiKey, w.modelID, w.contextWindow, w.maxOutput = "", "", "", ""
		w.temperature = ""
		w.authMode = ""
		w.reasoning, w.makeDefault, w.step = reasoningDraft{}, false, 1
		w.subtask = modelSubtaskFields{}
		if exists {
			w.protocol, w.baseURL, w.authMode = saved.Protocol, saved.BaseURL, saved.AuthMode
		}
		w.directModel = saved.HasAPIKey && w.credentialProvider != "" && !w.customProvider()
		if saved.HasAPIKey {
			w.continueToModel()
		}
	})
}

func (w *ModelWizard) enterKey(c *ui.Context) {
	name := w.provider.name
	if name == "" {
		name = locales.ModelCustom()
	}
	w.heading(c, name)
	var canDiscover bool
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			canDiscover = w.credentialFields(c)
		})
	})

	ui.Row(c).Gap(8).Wrap().Justify(ui.End).Children(func() {
		w.backOrCancel(c, w.intent.Provider == "", 0)
		label := locales.ModelManual()
		if canDiscover {
			label = locales.ActionContinue()
		}
		if actionCursor(ui.PrimaryButton(c, label), true).Clicked() {
			w.lastToastErr = ""
			w.continueToModel()
		}
	})
}

func (w *ModelWizard) customProvider() bool {
	return w.provider.name == "" && w.provider.id == "custom"
}

func (w *ModelWizard) credentialFields(c *ui.Context) bool {
	if w.customProvider() {
		label := locales.ModelProviderId()
		ui.Text(c, label)
		ui.TextInput(c, &w.providerID).Label(label).FillWidth()
		w.syncCredentialProvider()
	}
	saved, exists := w.savedProvider(strings.TrimSpace(w.providerID))
	if w.intent.NewProvider && exists {
		w.message(c, locales.ModelProviderAlreadyConfigured(), true)
		return false
	}
	if w.customProvider() {
		msg := locales.In(c.Locale())
		ui.Text(c, msg.ModelProtocol())
		dropdownAction(c, w.theme, modelInterfaceLabel(msg, w.protocol), !exists, w.theme.Text).
			Label(msg.ModelProtocol()).FillWidth().Justify(ui.SpaceBetween).
			Background(nrgba(w.theme.Surface)).PopoverMenuButton(func(m *ui.Menu) {
			for _, name := range wizardProtocols {
				if m.Item(modelInterfaceLabel(msg, name)).ID(name).Radio(name == w.protocol).Chosen() && name != w.protocol {
					// 旧接口的预设或自定义对象不能随意带到另一种请求格式。
					w.protocol, w.reasoning = name, reasoningDraft{}
					if name != protocolAnthropic {
						w.authMode = ""
					}
				}
			}
		})
		w.message(c, msg.ModelInterfaceHint(), false)
		label := msg.ModelBaseUrl()
		ui.Text(c, label)
		ui.TextInput(c, &w.baseURL).Label(label).Placeholder("https://api.example.com/v1").FillWidth().Disabled(exists)
	} else {
		w.message(c, w.baseURL, false)
	}
	if !saved.HasAPIKey {
		w.keyField(c, false)
	}
	canDiscover := w.discoverySupported && saved.HasAPIKey
	if !saved.HasAPIKey {
		w.message(c, locales.ModelDiscoverNeedsSaved(), false)
	} else if !w.discoverySupported {
		w.message(c, locales.ModelDiscoverUnsupported(), false)
	}
	return canDiscover
}

// syncCredentialProvider 不把密钥或上一个已保存服务商的端点带到另一个服务商。
func (w *ModelWizard) syncCredentialProvider() {
	id, previous := strings.TrimSpace(w.providerID), w.credentialProvider
	if id == previous {
		return
	}
	w.credentialProvider, w.apiKey, w.err = id, "", ""
	w.modelID, w.contextWindow, w.maxOutput = "", "", ""
	w.temperature = ""
	w.authMode = ""
	w.reasoning, w.makeDefault = reasoningDraft{}, false
	w.subtask = modelSubtaskFields{}
	if saved, ok := w.savedProvider(id); ok {
		w.baseURL, w.protocol, w.authMode = saved.BaseURL, saved.Protocol, saved.AuthMode
	} else if _, ok := w.savedProvider(previous); ok {
		w.baseURL, w.protocol, w.authMode = "", w.provider.protocol, ""
	}
}

func (w *ModelWizard) savedProvider(id string) (protocol.ConfigModel, bool) {
	return app.FirstProviderModel(w.config, id)
}

// Runtime 无 compare-and-set，只能拦住 App 已收到的配置变化。
func (w *ModelWizard) providerUnchanged(id string) bool {
	return w.hello != nil && w.hello == w.app.Hello() && app.SameModelProvider(w.config, w.app.Config(), id)
}

func (w *ModelWizard) continueToModel() {
	id, key := strings.TrimSpace(w.providerID), strings.TrimSpace(w.apiKey)
	if id == "" || strings.Contains(id, "/") || strings.IndexFunc(id, unicode.IsSpace) >= 0 {
		w.err = locales.ModelProviderIdInvalid()
		return
	}
	saved, exists := w.savedProvider(id)
	if w.intent.NewProvider && exists {
		w.err = locales.ModelProviderAlreadyConfigured()
		return
	}
	if !w.providerUnchanged(id) {
		w.err = locales.ModelConfigChanged()
		return
	}
	if !exists && !validModelBaseURL(w.baseURL) {
		w.err = locales.ModelBaseUrlInvalid()
		return
	}
	if !saved.HasAPIKey && key == "" {
		w.err = locales.ModelApiKeyRequired()
		return
	}
	w.err, w.discoveryMessage, w.discovered, w.discoveryFailed, w.step = "", "", nil, false, 2
	w.discoveryStarted = false
}

func (w *ModelWizard) setDiscoveryCandidates(provider string, models []string) {
	seen := make(map[string]bool, len(models))
	if config := w.app.Config(); config != nil {
		for _, model := range config.Models {
			if model.Provider == provider {
				seen[model.Model] = true
			}
		}
	}
	hadResults := false
	for _, model := range models {
		model = strings.TrimSpace(model)
		if model == "" {
			continue
		}
		hadResults = true
		if !seen[model] {
			w.discovered = append(w.discovered, model)
			seen[model] = true
		}
	}
	if len(w.discovered) == 0 {
		w.discoveryMessage = locales.ModelDiscoverEmpty()
		if hadResults {
			w.discoveryMessage = locales.ModelDiscoverNoNew()
		}
	}
}

func validModelBaseURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != "" &&
		u.User == nil && !strings.ContainsAny(raw, "?#")
}

func (w *ModelWizard) pickModel(c *ui.Context) {
	editing := w.intent.EditRef != ""
	if editing {
		w.heading(c, locales.In(c.Locale()).ModelEdit())
		w.message(c, w.intent.EditRef, false)
	} else {
		w.heading(c, w.Title())
		w.message(c, wizardProviderName(strings.TrimSpace(w.providerID)), false)
	}
	var applyChoice func()
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			if editing {
				w.message(c, w.baseURL, false)
				w.protocolPicker(c)
				w.authModePicker(c)
			} else {
				applyChoice = w.modelPicker(c)
				// 新增与编辑一致：已有或预设服务商下可改接口；自定义新服务商
				// 在凭据步已经选过接口，这里不重复展示。
				if !w.customProvider() {
					w.message(c, w.baseURL, false)
					w.protocolPicker(c)
					w.authModePicker(c)
				}
			}
			w.input(c, locales.ModelContextWindow(), &w.contextWindow, "")
			w.input(c, locales.ModelMaxOutput(), &w.maxOutput, "")
			if w.supportsTemperature() {
				w.input(c, locales.ModelTemperature(), &w.temperature, locales.ModelTemperaturePlaceholder())
			}
			// 自定义新服务商的接口在凭据步选择，认证方式留到模型步。
			if !editing && w.customProvider() {
				w.authModePicker(c)
			}
			w.reasoningPicker(c)
			w.subtask.view(c, w.theme, w.config)
			if editing {
				w.keyField(c, w.editing.HasAPIKey)
			} else {
				actionCursor(ui.Checkbox(c, &w.makeDefault, locales.ModelSetDefault()), true)
			}
		})
	})
	if applyChoice != nil {
		applyChoice()
	}
	ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
		if w.discovering {
			w.backOrCancel(c, false, 0)
		} else if !editing && w.directModel && w.intent.Provider == "" {
			w.backOrCancel(c, true, 0)
		} else {
			w.backOrCancel(c, !editing && !w.directModel, 1)
		}
		if actionCursor(ui.PrimaryButton(c, locales.ModelSave()).Disabled(w.discovering), !w.discovering).Clicked() {
			w.lastToastErr = ""
			w.save()
		}
	})
}

// protocolPicker 让编辑或新增中的模型改接口类型。
//
// 同一服务商下每个模型可能用不同接口，新增和编辑都不锁死。
// 改接口会重置思考强度：预设表按接口分组，旧档位对新接口无意义。
func (w *ModelWizard) protocolPicker(c *ui.Context) {
	msg := locales.In(c.Locale())
	ui.Text(c, msg.ModelProtocol())
	dropdownAction(c, w.theme, modelInterfaceLabel(msg, w.protocol), true, w.theme.Text).
		Label(msg.ModelProtocol()).FillWidth().Justify(ui.SpaceBetween).
		Background(nrgba(w.theme.Surface)).PopoverMenuButton(func(m *ui.Menu) {
		for _, name := range wizardProtocols {
			if m.Item(modelInterfaceLabel(msg, name)).ID(name).Radio(name == w.protocol).Chosen() && name != w.protocol {
				w.protocol = name
				// 自定义 JSON 是用户手写的，可能仍适用，保留并提示；
				// 内置预设绑定旧接口，直接重置。
				if w.reasoning.choice != reasoningCustom {
					w.reasoning = reasoningDraft{}
				}
				if name != protocolAnthropic {
					w.authMode = ""
				}
			}
		}
	})
	w.message(c, msg.ModelInterfaceHint(), false)
}

func (w *ModelWizard) keyField(c *ui.Context, saved bool) {
	label := locales.ModelApiKey()
	ui.Text(c, label)
	ui.TextInput(c, &w.apiKey).Label(label).Password().FillWidth()
	if saved {
		w.message(c, locales.ModelSavedKey(), false)
	}
}

func (w *ModelWizard) backOrCancel(c *ui.Context, back bool, step int) {
	if back {
		if quietTextAction(c, w.theme, locales.ActionPrevious(), true).Clicked() {
			w.err, w.step = "", step
			if step == 0 {
				w.apiKey = ""
			}
		}
	} else if w.close != nil && quietTextAction(c, w.theme, locales.ActionCancel(), true).Clicked() {
		w.close()
	}
}

func (w *ModelWizard) input(c *ui.Context, label string, value *string, placeholder string) {
	ui.Text(c, label)
	ui.TextInput(c, value).Label(label).Placeholder(placeholder).FillWidth()
}

// run 的后台任务只返回闭包，实际状态更新（包括关闭检查）交给向导自己的 Window.Update。
func (w *ModelWizard) run(status string, work func(context.Context) func()) {
	if w.busy != "" || w.closed || w.update == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	w.busy, w.err, w.cancel = status, "", cancel
	update := w.update
	go func() {
		defer cancel()
		apply := work(ctx)
		update(func() {
			if w.closed {
				return
			}
			w.busy, w.cancel = "", nil
			apply()
		})
	}()
}

var openModelWizardWithIntent func(*app.App, ModelWizardIntent)

// openModelWizard 供聊天和首次设置使用，不锁定服务商。
func openModelWizard(a *app.App) {
	if openModelWizardWithIntent != nil {
		openModelWizardWithIntent(a, ModelWizardIntent{})
	}
}

func SetOpenModelWizardWithIntent(fn func(*app.App, ModelWizardIntent)) {
	openModelWizardWithIntent = fn
}
