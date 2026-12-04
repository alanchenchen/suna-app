package ui

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestOpenAttachmentsDoesNotCreateAndReportsErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "images")
	called := false
	open := func(path string) error { called = true; return errors.New("open failed") }
	if err := openAttachments(dir, open); err == nil || err.Error() != locales.SettingsAttachmentsMissing() || called {
		t.Fatalf("missing directory: err=%v, called=%v", err, called)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory was created: %v", err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := openAttachments(dir, open); err == nil || !strings.Contains(err.Error(), "open failed") || !called {
		t.Fatalf("open error: %v", err)
	}
	if err := openAttachments(dir, func(path string) error {
		if path != dir {
			t.Errorf("path=%q", path)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsMCPWireAndPending(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	requests := make(chan wizardRequest, 10)
	release := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		stop := context.AfterFunc(t.Context(), func() { _ = conn.Close() })
		defer stop()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		for {
			var req wizardRequest
			if dec.Decode(&req) != nil {
				return
			}
			switch req.Method {
			case protocol.MethodRuntimeHello:
				methods := append(slices.Clone(protocol.RequiredMethods), protocol.MethodConfigGet, protocol.MethodMCPList, protocol.MethodMCPToggle, protocol.MethodMCPReload)
				writeWizardReply(enc, req.ID, protocol.HelloResult{Catalog: protocol.Catalog{Methods: methods}}, nil)
			case protocol.MethodConfigGet:
				writeWizardReply(enc, req.ID, workspaceFixture(), nil)
			case protocol.MethodMCPToggle:
				requests <- req
				select {
				case <-release:
				case <-t.Context().Done():
					return
				}
				writeWizardReply(enc, req.ID, nil, &protocol.RPCError{Code: -32603, Message: "toggle rejected"})
			case protocol.MethodMCPReload:
				requests <- req
				writeWizardReply(enc, req.ID, map[string]string{"status": "ok"}, nil)
			default:
				requests <- req
				writeWizardReply(enc, req.ID, map[string]any{"servers": []any{}}, nil)
			}
		}
	}()
	a := app.New()
	a.SetEndpointForTest(listener.Addr().String())
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	a.SetMCPServersForTest([]protocol.MCPServerInfo{{ID: "one", Name: "example-server", State: protocol.MCPServerDisabled}})
	s := NewSettings(a)
	s.tab = SettingsAdvanced
	s.resourcesFor = a.Hello()
	updates := make(chan func(), 4)
	s.BindWindow(func(f func()) { updates <- f })
	t.Cleanup(s.Close)
	tester := myui.NewTester(s.View, 600, 800)
	workspaceClick(t, tester, locales.ActionEnable())
	req := nextWizardRequest(t, requests, protocol.MethodMCPToggle)
	var toggle map[string]any
	if err := json.Unmarshal(req.Params, &toggle); err != nil {
		t.Fatal(err)
	}
	if len(toggle) != 2 || toggle["name"] != "example-server" || toggle["active"] != true {
		t.Fatalf("toggle=%s", req.Params)
	}
	// MCP 切换不占用 busy：窗口保持可用，只把这一行标成启动中。
	workspaceText(t, tester, locales.McpStarting())
	if s.busy {
		t.Fatal("mcp toggle must not block the whole window")
	}
	if !s.mcpPending["example-server"] {
		t.Fatal("mcp server not marked pending")
	}
	close(release)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, "toggle rejected")
	a.HandleMCPUpdated(protocol.MCPUpdatedParams{Server: protocol.MCPServerInfo{ID: "one", Name: "example-server", State: protocol.MCPServerActive}})
	tester.Frame()
	workspaceClick(t, tester, locales.McpReload())
	req = nextWizardRequest(t, requests, protocol.MethodMCPReload)
	var reload map[string]any
	if err := json.Unmarshal(req.Params, &reload); err != nil {
		t.Fatal(err)
	}
	if len(reload) != 1 || reload["name"] != "example-server" {
		t.Fatalf("reload=%s", req.Params)
	}
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceNoRequest(t, requests)
}

func TestSettingsMCPUnsupported(t *testing.T) {
	a, requests := wizardServer(t, workspaceFixture(), nil, nil)
	a.SetMCPServersForTest([]protocol.MCPServerInfo{{ID: "one", Name: "stale", State: protocol.MCPServerActive}})
	s := NewSettings(a)
	s.tab = SettingsAdvanced
	s.resourcesFor = a.Hello()
	s.BindWindow(func(func()) { t.Error("unexpected request") })
	tester := myui.NewTester(s.View, 600, 800)
	workspaceText(t, tester, locales.SettingsMCPUnsupported())
	if tester.HasText("stale") {
		t.Fatal("stale MCP list shown without capability")
	}
	workspaceNoRequest(t, requests)
}

func TestSettingsResourcesFailureRetry(t *testing.T) {
	for _, tc := range []struct {
		method, empty string
	}{
		{protocol.MethodSkillList, locales.SettingsNoSkills()},
		{protocol.MethodMCPList, locales.SettingsNoMCP()},
		{protocol.MethodMemoryList, locales.SettingsNoMemory()},
	} {
		t.Run(tc.method, func(t *testing.T) {
			a, server := connectFake(t)
			server.FailNext(tc.method, "list rejected")
			s := NewSettings(a)
			s.tab = SettingsAdvanced
			updates := make(chan func(), 4)
			s.BindWindow(func(f func()) { updates <- f })
			t.Cleanup(s.Close)
			tester := myui.NewTester(s.View, 600, 800)
			if tester.HasText(tc.empty) {
				t.Fatal("empty state shown while loading")
			}
			nextWizardUpdate(t, updates)()
			tester.Frame()
			workspaceText(t, tester, "list rejected")
			workspaceText(t, tester, locales.ActionRetry())
			for _, other := range []string{locales.SettingsNoSkills(), locales.SettingsNoMCP(), locales.SettingsNoMemory()} {
				if other != tc.empty {
					workspaceText(t, tester, other)
				}
			}
			count := func() int {
				n := 0
				for _, call := range server.Calls() {
					if call == tc.method {
						n++
					}
				}
				return n
			}
			tester.Frame()
			if count() != 1 {
				t.Fatalf("unexpected automatic retry: %d calls", count())
			}
			if tester.HasText(tc.empty) {
				t.Fatal("failed list shown as empty")
			}
			workspaceClick(t, tester, locales.ActionRetry())
			nextWizardUpdate(t, updates)()
			tester.Frame()
			workspaceText(t, tester, tc.empty)
			if tester.HasText("list rejected") || tester.HasText(locales.ActionRetry()) {
				t.Fatal("retry did not clear failure")
			}
		})
	}
}

func TestSettingsAttachmentsUserWorkflow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, _ := connectFake(t)
	s := NewSettings(a)
	var opened []string
	s.openAttachmentPath = func(path string) error { opened = append(opened, path); return nil }
	tester := myui.NewTester(s.View, 600, 800)
	workspaceText(t, tester, locales.SettingsAttachmentsNoChat())
	if len(opened) != 0 {
		t.Fatal("opened without a click")
	}
	if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	workspaceText(t, tester, locales.SettingsAttachmentsThisChat())
	dir, err := attachmentsDir(a.CurrentSessionID())
	if err != nil {
		t.Fatal(err)
	}
	workspaceClick(t, tester, locales.ActionOpenFolder())
	workspaceText(t, tester, locales.SettingsAttachmentsMissing())
	if len(opened) != 0 {
		t.Fatal("opened missing directory")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("directory created: %v", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	workspaceClick(t, tester, locales.ActionOpenFolder())
	if len(opened) != 1 || opened[0] != dir {
		t.Fatalf("opened %v, want %s", opened, dir)
	}
	s.openAttachmentPath = func(string) error { return errors.New("shell failed") }
	workspaceClick(t, tester, locales.ActionOpenFolder())
	workspaceText(t, tester, locales.SettingsAttachmentsOpenError()+"shell failed")
}
