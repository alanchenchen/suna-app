package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// ErrModelConfigChanged 表示 Runtime 最新配置与用户看到的快照不一致。
var ErrModelConfigChanged = errors.New("model configuration changed")

// ErrTemperatureUnsupported 表示 Runtime 没有保存 temperature。
// 旧版 Runtime 会静默忽略未知字段，保存后不回读就会伪装成成功。
var ErrTemperatureUnsupported = errors.New("runtime does not store temperature")

// ModelByRef 按完整引用查找模型；模型 ID 本身也可能包含斜杠。
func ModelByRef(config *protocol.ConfigParams, ref string) (protocol.ConfigModel, bool) {
	if config != nil && ref != "" {
		for _, model := range config.Models {
			if model.Ref() == ref {
				return model, true
			}
		}
	}
	return protocol.ConfigModel{}, false
}

// FirstProviderModel 与 Runtime v0.32.3 发现接口一致，按配置顺序取服务商的第一条记录。
func FirstProviderModel(config *protocol.ConfigParams, provider string) (protocol.ConfigModel, bool) {
	if config != nil && provider != "" {
		for _, model := range config.Models {
			if model.Provider == provider {
				return model, true
			}
		}
	}
	return protocol.ConfigModel{}, false
}

// SameModelProvider 防止用旧端点或凭据状态新增模型，或把新近创建的服务商当成未配置。
func SameModelProvider(before, current *protocol.ConfigParams, provider string) bool {
	a, had := FirstProviderModel(before, provider)
	b, has := FirstProviderModel(current, provider)
	return before != nil && current != nil && had == has && a.BaseURL == b.BaseURL &&
		a.Protocol == b.Protocol && a.AuthMode == b.AuthMode && a.HasAPIKey == b.HasAPIKey && a.APIKeyHint == b.APIKeyHint
}

// ModelEdit 只发送可编辑字段。v0.32.3 保留缺省字段，使用 {} 重置 reasoning。
//
// Protocol 与 AuthMode 用指针：改协议时要把 auth_mode 显式清空，
// 而 omitempty 下空串发不出去。
type ModelEdit struct {
	Protocol        *string `json:"protocol,omitempty"`
	AuthMode        *string `json:"auth_mode,omitempty"`
	BaseURL         *string `json:"base_url,omitempty"`
	ContextWindow   int     `json:"context_window,omitempty"`
	MaxOutputTokens int     `json:"max_output_tokens,omitempty"`
	// Temperature 为 nil 时不发送（保持原值）；指向 nil 值表示显式 null 清空。
	Temperature *NullableFloat  `json:"temperature,omitempty"`
	Reasoning   *map[string]any `json:"reasoning,omitempty"`
	Strengths   *[]string       `json:"strengths,omitempty"`
	SubtaskFor  *[]string       `json:"subtask_for,omitempty"`
}

// NullableFloat 让字段既能被 omitempty 省略，也能显式序列化为 null。
//
// 协议用字段 presence 区分「保持原值」与「清空」，而 float64 的零值本身是
// 合法温度，指针又表达不了「清空」。
type NullableFloat struct {
	Value *float64
}

func (n NullableFloat) MarshalJSON() ([]byte, error) {
	if n.Value == nil {
		return []byte("null"), nil
	}
	return json.Marshal(*n.Value)
}

// EditModel 以 ref 更新指定模型，不回写身份或认证模式以外的元数据。
// 非空新密钥会替换整个服务商的共享凭据；留空则省略 api_key。
func (a *App) EditModel(ctx context.Context, hello *protocol.HelloResult, before protocol.ConfigModel, edit ModelEdit, apiKey string) error {
	ref := before.Ref()
	params := struct {
		Action   string    `json:"action"`
		ModelRef string    `json:"model_ref"`
		Model    ModelEdit `json:"model"`
		APIKey   string    `json:"api_key,omitempty"`
	}{protocol.ConfigActionUpsertModel, ref, edit, strings.TrimSpace(apiKey)}
	config, err := a.callConfigIf(ctx, hello, protocol.MethodConfigSet, params, func(current *protocol.ConfigParams) error {
		if model, ok := ModelByRef(current, ref); !ok || !reflect.DeepEqual(model, before) {
			return ErrModelConfigChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	model, exists := ModelByRef(config, ref)
	if !exists {
		return fmt.Errorf("runtime did not confirm the requested model edit")
	}
	// 填了温度却没有存下来，说明 Runtime 不认识这个字段。
	if edit.Temperature != nil && !sameTemperature(edit.Temperature.Value, model.Temperature) {
		return ErrTemperatureUnsupported
	}
	if edit.ContextWindow != 0 && model.ContextWindow != edit.ContextWindow ||
		edit.MaxOutputTokens != 0 && model.MaxOutputTokens != edit.MaxOutputTokens ||
		edit.Reasoning != nil && !sameReasoning(*edit.Reasoning, model.Reasoning) ||
		edit.Protocol != nil && model.Protocol != *edit.Protocol ||
		edit.AuthMode != nil && model.AuthMode != NormalizeAuthMode(*edit.AuthMode) ||
		edit.BaseURL != nil && model.BaseURL != *edit.BaseURL ||
		!matchesModelList(edit.Strengths, model.Strengths) || !matchesModelList(edit.SubtaskFor, model.SubtaskFor) ||
		params.APIKey != "" && !model.HasAPIKey {
		return fmt.Errorf("runtime did not confirm the requested model edit")
	}
	return nil
}

// NormalizeAuthMode 把协议占位的 "default" 归一到空串；其他值原样返回。
func NormalizeAuthMode(mode string) string {
	if mode == "default" {
		return ""
	}
	return mode
}

func matchesModelList(want *[]string, got []string) bool {
	return want == nil || slices.Equal(*want, got)
}

// sameTemperature 把「未配置」与任意数值视为两个不同状态。
func sameTemperature(want, got *float64) bool {
	if want == nil || got == nil {
		return want == nil && got == nil
	}
	return *want == *got
}

func sameReasoning(want, got map[string]any) bool {
	return len(want) == 0 && len(got) == 0 || reflect.DeepEqual(want, got)
}

// ModelDeletionDefault 预览删除默认模型时 Runtime v0.32.3 的替代选择。
// 客户端不另外发送激活请求，也不更改已有会话的模型引用。
func ModelDeletionDefault(config *protocol.ConfigParams, ref string) (fallback string, wasDefault bool) {
	if config == nil || config.ActiveModel != ref {
		return "", false
	}
	for _, model := range config.Models {
		if model.Ref() != ref {
			return model.Ref(), true
		}
	}
	return "", true
}

// DeleteModel 只删除确认过的完整 ref。
//
// deleteKey 为 true 且这是该服务商的最后一个模型时，Runtime 会一并删除共享密钥；
// 否则密钥保留，供以后新增同服务商模型复用。
func (a *App) DeleteModel(ctx context.Context, hello *protocol.HelloResult, before *protocol.ConfigParams, ref string, deleteKey bool) error {
	original, found := ModelByRef(before, ref)
	fallback, wasDefault := ModelDeletionDefault(before, ref)
	params := protocol.ConfigSetParams{Action: protocol.ConfigActionDeleteModel, ModelRef: ref, DeleteAPIKey: deleteKey}
	// Runtime 没有 compare-and-set；发送前只能比对本机已收到的最新快照。
	// 删除事务与默认模型的替换均由 Runtime 完成。
	config, err := a.callConfigIf(ctx, hello, protocol.MethodConfigSet, params, func(current *protocol.ConfigParams) error {
		model, ok := ModelByRef(current, ref)
		next, active := ModelDeletionDefault(current, ref)
		if !found || !ok || !reflect.DeepEqual(model, original) || next != fallback || active != wasDefault {
			return ErrModelConfigChanged
		}
		return nil
	})
	if err != nil {
		return err
	}
	if _, exists := ModelByRef(config, ref); exists || config.ActiveModel == ref {
		return fmt.Errorf("runtime did not confirm deletion of the requested model")
	}
	return nil
}
