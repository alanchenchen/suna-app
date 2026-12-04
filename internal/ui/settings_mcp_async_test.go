package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// MCP 启动期间窗口必须保持可用：只把该行标成启动中，不占 busy。
func TestSettingsMCPDoesNotBlockWindow(t *testing.T) {
	a, _ := connectFake(t)
	s := NewSettings(a)
	s.tab = SettingsAdvanced
	s.resourcesFor = a.Hello()
	a.SetMCPServersForTest([]protocol.MCPServerInfo{{ID: "one", Name: "slow-server", State: protocol.MCPServerDisabled}})
	t.Cleanup(s.Close)

	tester := ui.NewTester(s.View, 600, 800)
	tester.SetLocale("en")
	tester.Frame()

	msg := locales.In("en")
	workspaceClick(t, tester, msg.ActionEnable())

	// 切换立刻把该行标成启动中，且不占用全局 busy。
	if s.busy {
		t.Fatal("mcp toggle took the global busy flag")
	}
	if !s.mcpPending["slow-server"] {
		t.Fatal("server not marked pending")
	}
	tester.Frame()
	workspaceText(t, tester, msg.McpStarting())
	// 设置页签仍然可点：全局 busy 会禁用它。
	if err := tester.Click(msg.SettingsGeneral()); err != nil {
		t.Fatalf("settings tabs were blocked: %v", err)
	}
}

// 资源列表加载不占用全局 busy，窗口保持可用。
func TestSettingsResourceLoadDoesNotBlock(t *testing.T) {
	a, _ := connectFake(t)
	s := NewSettings(a)
	t.Cleanup(s.Close)

	s.loadResources(a.Hello())
	if s.busy {
		t.Fatal("resource load took the global busy flag")
	}
	if !s.loadingResources {
		t.Fatal("resource load not marked loading")
	}
}
