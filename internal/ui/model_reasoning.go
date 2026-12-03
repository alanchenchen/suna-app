package ui

import (
	"reflect"

	"github.com/alanchenchen/suna-app/locales"
)

type reasoningPreset struct {
	effort string
	params map[string]any
}

type reasoningGroup struct {
	name    string
	presets []reasoningPreset
}

func newReasoningGroup(name string, levels []string, encode func(string) map[string]any) reasoningGroup {
	group := reasoningGroup{name: name}
	for _, level := range levels {
		group.presets = append(group.presets, reasoningPreset{effort: level, params: encode(level)})
	}
	return group
}

// 以 TUI 已提供的预设为基线。接口只决定可选的参数形状，不代表服务商或模型一定支持该档位。
// 菜单、配置写入和读回识别使用同一份表；不按模型名推断能力。
var reasoningPresets = func() map[string][]reasoningGroup {
	gptLevels := []string{"none", "low", "medium", "high", "xhigh", "max"}
	return map[string][]reasoningGroup{
		"openai_chat": {
			newReasoningGroup("GPT", gptLevels, func(effort string) map[string]any {
				return map[string]any{"reasoning_effort": effort}
			}),
			newReasoningGroup("DeepSeek V4", []string{"none", "high", "max"}, func(effort string) map[string]any {
				if effort == "none" {
					return map[string]any{"thinking": map[string]any{"type": "disabled"}}
				}
				return map[string]any{"thinking": map[string]any{"type": "enabled"}, "reasoning_effort": effort}
			}),
		},
		"openai_responses": {newReasoningGroup("GPT", gptLevels, func(effort string) map[string]any {
			return map[string]any{"reasoning": map[string]any{"effort": effort, "summary": "auto"}}
		})},
		"anthropic": {newReasoningGroup("Claude", gptLevels, func(effort string) map[string]any {
			if effort == "none" {
				return map[string]any{"thinking": map[string]any{"type": "disabled"}}
			}
			return map[string]any{
				"thinking":      map[string]any{"type": "adaptive", "display": "summarized"},
				"output_config": map[string]any{"effort": effort},
			}
		})},
	}
}()

func reasoningEffortLabel(msg locales.Messages, effort string) string {
	switch effort {
	case "none":
		return msg.ModelReasoningOff()
	case "low":
		return msg.ModelReasoningLow()
	case "medium":
		return msg.ModelReasoningMedium()
	case "high":
		return msg.ModelReasoningHigh()
	case "xhigh":
		return msg.ModelReasoningVeryHigh()
	case "max":
		return msg.ModelReasoningMax()
	}
	return ""
}

func reasoningPresetLabel(msg locales.Messages, group, effort string) string {
	label := reasoningEffortLabel(msg, effort)
	if group == "Claude" && effort != "none" {
		label = msg.ModelReasoningAdaptive(label)
	}
	return group + " · " + label
}

// reasoningPresentation 仅在参数完全匹配时展示档名；额外的参数也视为自定义。
func reasoningPresentation(msg locales.Messages, protocol string, params map[string]any) (full, badge string) {
	if len(params) == 0 {
		return msg.ModelReasoningDefault(), ""
	}
	for _, group := range reasoningPresets[protocol] {
		for _, preset := range group.presets {
			if reflect.DeepEqual(params, preset.params) {
				if preset.effort == "none" {
					badge = msg.ModelReasoningBadgeOff()
				} else {
					badge = msg.ModelReasoningStrength(reasoningEffortLabel(msg, preset.effort))
				}
				return reasoningPresetLabel(msg, group.name, preset.effort), badge
			}
		}
	}
	return msg.ModelReasoningCustomShort(), msg.ModelReasoningBadgeCustom()
}

func modelInterfaceLabel(msg locales.Messages, name string) string {
	switch name {
	case "openai_chat":
		return msg.ModelInterfaceChat()
	case "openai_responses":
		return msg.ModelInterfaceResponses()
	case "anthropic":
		return msg.ModelInterfaceMessages()
	default:
		return msg.ModelInterfaceUnknown()
	}
}
