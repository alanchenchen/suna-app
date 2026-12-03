package app

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestModelProviderSnapshot(t *testing.T) {
	first := protocol.ConfigModel{Provider: "example-provider", Model: "org/example-first", Protocol: "openai_chat", BaseURL: "https://api.example.com/v1", HasAPIKey: true, APIKeyHint: "••••"}
	second := protocol.ConfigModel{Provider: first.Provider, Model: "org/example-second", Protocol: first.Protocol, BaseURL: "https://api.example.com/other/v1", HasAPIKey: true}
	before := &protocol.ConfigParams{Models: []protocol.ConfigModel{first, second}}
	if got, ok := FirstProviderModel(before, first.Provider); !ok || got.Ref() != first.Ref() {
		t.Fatal("provider was not resolved using the same ordering as Runtime discovery")
	}
	if got, ok := ModelByRef(before, second.Ref()); !ok || got.Model != second.Model {
		t.Fatal("model ref did not match the entire model ID")
	}
	after := *before
	after.ActiveModel = second.Ref()
	if !SameModelProvider(before, &after, first.Provider) {
		t.Fatal("changing the default must not invalidate provider setup")
	}
	after.Models = []protocol.ConfigModel{second, first}
	if SameModelProvider(before, &after, first.Provider) {
		t.Fatal("a different discovery endpoint must invalidate provider setup")
	}
	first.APIKeyHint = "••••changed"
	after.Models = []protocol.ConfigModel{first, second}
	if SameModelProvider(before, &after, first.Provider) {
		t.Fatal("a changed credential hint must invalidate provider setup without reading the key")
	}
}
