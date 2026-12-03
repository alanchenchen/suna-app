package protocol

import (
	"encoding/json"
	"testing"
)

// 握手返回必须按 catalog 判断能力，不得依赖版本号。
func TestCatalogCapability(t *testing.T) {
	catalog := Catalog{
		Methods:       []string{MethodSessionList, MethodAgentSendMessage},
		Notifications: []string{NotifyAgentDelta},
		Features:      []string{"agent.steer.text"},
	}
	if !catalog.HasMethod(MethodSessionList) {
		t.Fatal("HasMethod(session.list) = false, want true")
	}
	if catalog.HasMethod(MethodSessionCreate) {
		t.Fatal("HasMethod(session.create) = true, want false")
	}
	if !catalog.HasNotification(NotifyAgentDelta) {
		t.Fatal("HasNotification(agent.delta) = false, want true")
	}
	if !catalog.HasFeature("agent.steer.text") {
		t.Fatal("HasFeature(agent.steer.text) = false, want true")
	}
}

// 结构化错误必须能按 kind 分类，供 UI 决定恢复动作。
func TestRPCErrorDecode(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want ErrorData
	}{
		{
			name: "runtime unavailable retryable",
			raw:  `{"kind":"runtime_unavailable","reason":"starting","retryable":true}`,
			want: ErrorData{Kind: "runtime_unavailable", Reason: "starting", Retryable: true},
		},
		{
			name: "empty data",
			raw:  ``,
			want: ErrorData{},
		},
		{
			name: "unknown fields ignored",
			raw:  `{"kind":"internal_error","extra":1}`,
			want: ErrorData{Kind: "internal_error"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := &RPCError{Code: -32603, Message: "boom"}
			if tt.raw != "" {
				err.Data = json.RawMessage(tt.raw)
			}
			if got := err.Decode(); got != tt.want {
				t.Fatalf("Decode() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// 模型引用格式必须与 session.model_ref 一致。
func TestConfigModelRef(t *testing.T) {
	tests := []struct {
		name string
		in   ConfigModel
		want string
	}{
		{name: "provider and model", in: ConfigModel{Provider: "openai", Model: "gpt-4.1"}, want: "openai/gpt-4.1"},
		{name: "model only", in: ConfigModel{Model: "gpt-4.1"}, want: "gpt-4.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.in.Ref(); got != tt.want {
				t.Fatalf("Ref() = %q, want %q", got, tt.want)
			}
		})
	}
}
