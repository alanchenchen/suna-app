package ui

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

func (w *ModelWizard) save() {
	if w.closed || w.busy != "" || w.step != 2 {
		return
	}
	editing := w.intent.EditRef != ""
	id := strings.TrimSpace(w.modelID)
	if editing {
		id = w.editing.Model
	} else if id == "" {
		w.err = locales.ModelPickRequired()
		return
	}
	provider, key := strings.TrimSpace(w.providerID), strings.TrimSpace(w.apiKey)
	if !w.providerUnchanged(provider) {
		w.err = locales.ModelConfigChanged()
		return
	}
	if !editing {
		ref := (protocol.ConfigModel{Provider: provider, Model: id}).Ref()
		if _, exists := app.ModelByRef(w.app.Config(), ref); exists {
			w.err = locales.ModelAlreadyConfigured()
			return
		}
	} else if !w.editing.HasAPIKey && key == "" {
		w.err = locales.ModelApiKeyRequired()
		return
	}
	contextWindow, contextErr := strconv.Atoi(strings.TrimSpace(w.contextWindow))
	maxOutput, outputErr := strconv.Atoi(strings.TrimSpace(w.maxOutput))
	if contextErr != nil || outputErr != nil || maxOutput <= 0 || contextWindow <= maxOutput {
		w.err = locales.ModelLimitsInvalid()
		return
	}
	temperature, temperatureErr := parseTemperature(w.temperature)
	if temperatureErr != nil {
		w.err = locales.ModelTemperatureInvalid()
		return
	}
	strengths, subtaskFor, valid := w.subtask.changes(w.editing)
	if !valid {
		w.err = locales.ModelSubtaskPatternsRequired()
		return
	}
	params, valid := w.reasoning.params(w.protocol)
	if !valid {
		w.reasoning.invalid = true
		return
	}
	a, hello := w.app, w.hello
	var write func(context.Context) error
	if editing {
		before := w.editing
		edit := app.ModelEdit{Strengths: strengths, SubtaskFor: subtaskFor}
		if contextWindow != before.ContextWindow {
			edit.ContextWindow = contextWindow
		}
		if maxOutput != before.MaxOutputTokens {
			edit.MaxOutputTokens = maxOutput
		}
		if w.reasoning.choice != reasoningUnchanged {
			// 省略保留原设置；显式空对象恢复模型默认，不等同于关闭思考。
			if params == nil {
				params = map[string]any{}
			}
			edit.Reasoning = &params
		}
		if w.supportsTemperature() && !sameTemperatureInput(temperature, before.Temperature) {
			edit.Temperature = &temperature
		}
		if w.protocol != before.Protocol {
			protocol := w.protocol
			edit.Protocol = &protocol
			// auth_mode 只被 anthropic 支持：换成其他接口时必须显式恢复默认，
			// 否则 Runtime 的 NormalizeModels 会拒绝整个配置。
			if w.protocol != protocolAnthropic {
				mode := authModeDefault
				edit.AuthMode = &mode
			} else if w.authMode != before.AuthMode {
				mode := w.authMode
				edit.AuthMode = &mode
			}
		} else if w.authMode != before.AuthMode {
			mode := w.authMode
			edit.AuthMode = &mode
		}
		write = func(ctx context.Context) error { return a.EditModel(ctx, hello, before, edit, key) }
	} else {
		saved, _ := w.savedProvider(provider)
		// 接口未变且 Runtime 不支持选择时保持服务商原值；否则按表单值写入，
		// 切到非 Anthropic 时 protocolPicker 已清空。
		authMode := saved.AuthMode
		if w.protocol != saved.Protocol || w.authModeOptions() != nil {
			authMode = w.authMode
			// 空串在 omitempty 下发不出去，会被当成“保持原值”；显式发送 default。
			if authMode == "" {
				authMode = authModeDefault
			}
		}
		model := protocol.ConfigModelInput{
			Provider: provider, Model: id, Protocol: w.protocol, AuthMode: authMode,
			BaseURL: strings.TrimSpace(w.baseURL), ContextWindow: contextWindow, MaxOutputTokens: maxOutput,
			Temperature: temperature.Value, Reasoning: params, Strengths: strengths, SubtaskFor: subtaskFor,
		}
		makeDefault, before := w.makeDefault, w.config
		write = func(ctx context.Context) error { return a.SaveModel(ctx, hello, before, model, key, makeDefault) }
	}
	w.run(locales.ModelSaving(), func(ctx context.Context) func() {
		err := write(ctx)
		return func() {
			if errors.Is(err, app.ErrModelConfigChanged) {
				w.err = locales.ModelConfigChanged()
				return
			}
			if errors.Is(err, app.ErrTemperatureUnsupported) {
				w.err = locales.ModelTemperatureUnsupported()
				return
			}
			if err != nil {
				detail := err.Error()
				if key != "" {
					detail = strings.ReplaceAll(detail, key, "[REDACTED]")
				}
				w.err = locales.ModelSaveError() + detail
				return
			}
			w.apiKey, w.savedModel = "", id
			// 保存成功就直接关窗：设置页会从 Runtime 重读配置并刷新，
			// 再停在一个「已保存 + 完成」页上只会多一次点击。
			if w.close != nil {
				w.close()
			}
		}
	})
}
