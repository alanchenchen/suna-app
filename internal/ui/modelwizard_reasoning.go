package ui

import (
	"encoding/json"
	"reflect"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

type reasoningChoice uint8

const (
	reasoningUnchanged reasoningChoice = iota
	reasoningDefault
	reasoningBuiltin
	reasoningCustom
)

// reasoningDraft 只保存向导内的编辑意图；未修改时不把读回的参数写回 Runtime。
type reasoningDraft struct {
	choice  reasoningChoice
	group   string
	effort  string
	custom  string
	invalid bool
}

func (r *reasoningDraft) params(protocol string) (map[string]any, bool) {
	switch r.choice {
	case reasoningUnchanged, reasoningDefault:
		return nil, true
	case reasoningBuiltin:
		for _, group := range reasoningPresets[protocol] {
			if group.name != r.group {
				continue
			}
			for _, preset := range group.presets {
				if preset.effort == r.effort {
					return preset.params, true
				}
			}
		}
	case reasoningCustom:
		var parsed map[string]any
		if err := json.Unmarshal([]byte(r.custom), &parsed); err == nil && parsed != nil {
			return parsed, true
		}
	}
	return nil, false
}

func (r *reasoningDraft) openCustom(protocol string, original map[string]any) {
	if r.choice != reasoningCustom {
		params := original
		if r.choice != reasoningUnchanged {
			params, _ = r.params(protocol)
		}
		if len(params) == 0 {
			r.custom = "{}"
		} else if pretty, err := json.MarshalIndent(params, "", "  "); err == nil {
			r.custom = string(pretty)
		}
	}
	r.choice, r.invalid = reasoningCustom, false
}

func (w *ModelWizard) reasoningPicker(c *ui.Context) {
	msg := locales.In(c.Locale())
	r := &w.reasoning
	original := w.editing.Reasoning
	selected := msg.ModelReasoningDefault()
	switch r.choice {
	case reasoningUnchanged:
		selected, _ = reasoningPresentation(msg, w.protocol, original)
	case reasoningBuiltin:
		selected = reasoningPresetLabel(msg, r.group, r.effort)
	case reasoningCustom:
		selected = msg.ModelReasoningCustomShort()
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg.ModelReasoning()).Grow(1).MinWidth(0)
		button := dropdownAction(c, w.theme, selected, true, w.theme.Text).
			MaxWidthPercent(64).Description(msg.ModelReasoning()).Background(nrgba(w.theme.Surface))
		button.PopoverMenuButton(func(m *ui.Menu) {
			if w.intent.EditRef != "" && r.choice != reasoningUnchanged {
				if m.Item(msg.ModelKeepReasoning()).Chosen() {
					*r = reasoningDraft{}
				}
			}
			if m.Item(msg.ModelReasoningDefault()).Radio(r.choice == reasoningDefault || r.choice == reasoningUnchanged && len(original) == 0).Chosen() {
				*r = reasoningDraft{choice: reasoningDefault}
			}
			for _, group := range reasoningPresets[w.protocol] {
				m.Separator()
				m.Item(group.name).Disabled(true)
				for _, preset := range group.presets {
					selected := r.choice == reasoningBuiltin && r.group == group.name && r.effort == preset.effort ||
						r.choice == reasoningUnchanged && reflect.DeepEqual(original, preset.params)
					if m.Item(reasoningPresetLabel(msg, group.name, preset.effort)).ID(group.name + ":" + preset.effort).Radio(selected).Chosen() {
						*r = reasoningDraft{choice: reasoningBuiltin, group: group.name, effort: preset.effort}
					}
				}
			}
			m.Separator()
			if m.Item(msg.ModelReasoningCustom()).Radio(r.choice == reasoningCustom).Chosen() {
				r.openCustom(w.protocol, original)
			}
		})
	})
	w.message(c, msg.ModelReasoningHint(), false)
	if r.choice == reasoningCustom {
		input := ui.TextArea(c, &r.custom).Label(msg.ModelReasoningCustomShort()).Font("monospace").Lines(3, 6).FillWidth()
		if input.Changed() {
			r.invalid = false
		}
		if r.invalid {
			w.message(c, msg.ModelReasoningJSONInvalid(), true)
		} else {
			w.message(c, msg.ModelReasoningJSONHint(), false)
		}
	}
}
