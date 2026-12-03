package app

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// notification 构造一条通知。
func notification(t *testing.T, method string, params any) protocol.Notification {
	t.Helper()
	data, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	return protocol.Notification{Method: method, Params: data}
}

// config.state 必须重建本地配置快照。
func TestHandleConfigState(t *testing.T) {
	a := New()
	a.handleAppNotification(notification(t, protocol.NotifyConfigState, protocol.ConfigParams{
		Models: []protocol.ConfigModel{
			{Provider: "openai", Model: "gpt-4.1"},
		},
		ActiveModel: "openai/gpt-4.1",
		GuardMode:   "smart",
	}))

	config := a.Config()
	if config == nil {
		t.Fatal("Config() = nil after config.state")
	}
	if len(config.Models) != 1 {
		t.Fatalf("models = %d, want 1", len(config.Models))
	}
	if config.ActiveModel != "openai/gpt-4.1" {
		t.Fatalf("ActiveModel = %q, want openai/gpt-4.1", config.ActiveModel)
	}
}

// memory.state 必须重建记忆列表。
func TestHandleMemoryState(t *testing.T) {
	a := New()
	a.handleAppNotification(notification(t, protocol.NotifyMemoryState, protocol.MemoryListResult{
		Memories: []protocol.MemoryItem{
			{ID: "m1", Content: "用户喜欢简洁"},
		},
	}))

	memories := a.Memory()
	if len(memories) != 1 {
		t.Fatalf("memories = %d, want 1", len(memories))
	}
	if memories[0].Content != "用户喜欢简洁" {
		t.Fatalf("content = %q", memories[0].Content)
	}
}

// mcp.updated 必须按 id 覆盖，而不是重建整个列表。
func TestHandleMCPUpdated(t *testing.T) {
	a := New()
	a.SetMCPServersForTest([]protocol.MCPServerInfo{
		{ID: "s1", Name: "files", State: protocol.MCPServerDisabled},
		{ID: "s2", Name: "search", State: protocol.MCPServerDisabled},
	})

	// 只更新 s1。
	a.handleAppNotification(notification(t, protocol.NotifyMCPUpdated, protocol.MCPUpdatedParams{
		Server: protocol.MCPServerInfo{ID: "s1", Name: "files", State: protocol.MCPServerActive},
	}))

	servers := a.MCPServers()
	if len(servers) != 2 {
		t.Fatalf("servers = %d, want 2 (no rebuild)", len(servers))
	}
	for _, server := range servers {
		switch server.ID {
		case "s1":
			if server.State != protocol.MCPServerActive {
				t.Fatalf("s1 state = %v, want active", server.State)
			}
		case "s2":
			if server.State != protocol.MCPServerDisabled {
				t.Fatalf("s2 state = %v, want unchanged disabled", server.State)
			}
		}
	}
}

// 未知 id 的 mcp.updated 必须追加，不能丢弃。
func TestHandleMCPUpdatedAppends(t *testing.T) {
	a := New()
	a.handleAppNotification(notification(t, protocol.NotifyMCPUpdated, protocol.MCPUpdatedParams{
		Server: protocol.MCPServerInfo{ID: "new", Name: "new-server", State: protocol.MCPServerStarting},
	}))

	servers := a.MCPServers()
	if len(servers) != 1 {
		t.Fatalf("servers = %d, want 1", len(servers))
	}
	if servers[0].ID != "new" {
		t.Fatalf("server id = %q, want new", servers[0].ID)
	}
}

// 未知 notification 必须被忽略，不能 panic。
func TestUnknownNotificationIgnored(t *testing.T) {
	a := New()
	a.handleAppNotification(protocol.Notification{
		Method: "some.unknown.event",
		Params: []byte(`{"x":1}`),
	})
}

// 畸形 payload 必须被忽略，不能 panic。
func TestMalformedNotificationIgnored(t *testing.T) {
	a := New()
	a.handleAppNotification(protocol.Notification{
		Method: protocol.NotifyConfigState,
		Params: []byte(`not json`),
	})
	if a.Config() != nil {
		t.Fatal("Config() set from malformed payload")
	}
}
