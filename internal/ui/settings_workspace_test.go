package ui

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestSettingsWorkspaceEdits(t *testing.T) {
	original := workspaceFixture()
	chosen := filepath.Join(original.Workspace, "a-linked-folder")
	physical := filepath.Join(original.Workspace, "the-physical-folder")
	current := original
	failed := false // only accessed by the fake's request handler
	release := make(chan struct{})
	a, requests := wizardServer(t, original, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		var p protocol.ConfigSetParams
		if err := json.Unmarshal(req.Params, &p); err != nil || p.Workspace == nil {
			return nil, &protocol.RPCError{Code: -32602, Message: "expected a workspace field"}
		}
		switch *p.Workspace {
		case chosen:
			select {
			case <-release:
			case <-t.Context().Done():
				return nil, &protocol.RPCError{Code: -32603, Message: "test ended before release"}
			}
			current.Workspace = physical // Runtime may return a different spelling after resolving a link.
		case "":
			if !failed {
				failed = true
				return nil, &protocol.RPCError{Code: -32602, Message: "workspace update rejected"}
			}
			current.Workspace = ""
		}
		result := current
		return &result, nil
	})
	s := NewSettings(a)
	updates := make(chan func(), 4)
	s.BindWindow(func(apply func()) { updates <- apply })
	t.Cleanup(s.Close)
	var selection, pickerStart string
	s.workspace.pick = func(current string) (string, error) {
		pickerStart = current
		return selection, nil
	}
	tester := myui.NewTester(s.View, 420, 480)
	workspaceText(t, tester, original.Workspace)
	workspaceNoRequest(t, requests)

	workspaceClick(t, tester, locales.CwdPick()) // cancel in the picker
	if pickerStart != original.Workspace || tester.HasText(locales.SettingsWorkspaceConfirm()) {
		t.Fatalf("picker cancellation: start %q, texts = %q", pickerStart, tester.Texts())
	}
	workspaceNoRequest(t, requests)
	selection = "   " // Runtime would normalize this to an empty boundary; App must not send it.
	workspaceClick(t, tester, locales.CwdPick())
	workspaceClick(t, tester, locales.ActionContinue())
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, locales.SettingsWorkspaceSaveError())
	workspaceText(t, tester, original.Workspace)
	workspaceNoRequest(t, requests)
	selection = chosen
	workspaceClick(t, tester, locales.CwdPick())
	workspaceText(t, tester, locales.SettingsWorkspaceConfirm())
	workspaceText(t, tester, chosen)
	workspaceNoRequest(t, requests)
	workspaceClick(t, tester, locales.ActionCancel())
	workspaceNoRequest(t, requests)
	workspaceText(t, tester, original.Workspace)

	workspaceClick(t, tester, locales.CwdPick())
	workspaceClick(t, tester, locales.ActionContinue())
	workspacePatch(t, nextWizardRequest(t, requests, protocol.MethodConfigSet), chosen)
	workspaceText(t, tester, locales.SettingsLoading())
	workspaceText(t, tester, original.Workspace)
	close(release)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, physical)
	workspaceNoRequest(t, requests)

	workspaceClick(t, tester, locales.ActionDisable())
	workspaceText(t, tester, locales.SettingsWorkspaceClearConfirm())
	workspaceNoRequest(t, requests)
	tester.Key(0, myui.KeyEscape)
	workspaceNoRequest(t, requests)
	workspaceText(t, tester, physical)

	workspaceClick(t, tester, locales.ActionDisable())
	workspaceClick(t, tester, locales.ActionContinue())
	workspacePatch(t, nextWizardRequest(t, requests, protocol.MethodConfigSet), "")
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, locales.SettingsWorkspaceSaveError())
	workspaceText(t, tester, "workspace update rejected")
	workspaceText(t, tester, physical)

	workspaceClick(t, tester, locales.ActionDisable())
	workspaceClick(t, tester, locales.ActionContinue())
	workspacePatch(t, nextWizardRequest(t, requests, protocol.MethodConfigSet), "")
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, locales.SettingsWorkspaceDisabled())
	if _, ok := tester.Find(locales.ActionDisable()); ok || tester.HasText(locales.SettingsWorkspaceSaveError()) {
		t.Fatalf("explicit clear should end in the off state without an error: %q", tester.Texts())
	}
	original.Workspace = ""
	if got := a.Config(); got == nil || !reflect.DeepEqual(*got, original) {
		t.Fatalf("cached config after clear = %+v, want %+v", got, original)
	}
	workspaceNoRequest(t, requests)
}

func TestSettingsWorkspaceFollowsExternalConfig(t *testing.T) {
	a, server := connectFake(t)
	s := NewSettings(a)
	s.BindWindow(func(func()) { t.Error("no settings operation expected") })
	changed := make(chan struct{}, 1)
	a.SetOnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	s.workspace.pick = func(current string) (string, error) { return filepath.Join(current, "next"), nil }
	tester := myui.NewTester(s.View, 420, 480)
	workspaceText(t, tester, locales.SettingsWorkspaceDisabled())
	first := workspaceFixture()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	push := func(value protocol.ConfigParams) {
		t.Helper()
		server.Push(protocol.NotifyConfigState, value)
		select {
		case <-changed:
		case <-ctx.Done():
			t.Fatal("no config change notification")
		}
		tester.Frame()
	}
	push(first)
	workspaceText(t, tester, first.Workspace)
	workspaceClick(t, tester, locales.CwdPick())
	workspaceText(t, tester, locales.SettingsWorkspaceConfirm())
	second := first
	second.Workspace = filepath.Join(first.Workspace, "terminal-edit")
	push(second)
	workspaceText(t, tester, second.Workspace)
	workspaceText(t, tester, locales.SettingsWorkspaceSaveError())
	if tester.HasText(locales.SettingsWorkspaceConfirm()) {
		t.Fatalf("outdated confirmation was not dismissed: %q", tester.Texts())
	}
	if got := server.Calls(); !reflect.DeepEqual(got, []string{protocol.MethodRuntimeHello, protocol.MethodConfigGet}) {
		t.Fatalf("unexpected calls while observing config: %v", got)
	}
}

func TestSettingsWorkspaceUnavailable(t *testing.T) {
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	s := NewSettings(a)
	s.BindWindow(func(func()) { t.Error("no settings operation expected") })
	tester := myui.NewTester(s.View, 420, 480)
	workspaceText(t, tester, locales.StatusConnecting())
	checkReadOnly := func() {
		t.Helper()
		for _, label := range []string{locales.SettingsWorkspaceDisabled(), locales.CwdPick(), locales.ActionDisable()} {
			if _, ok := tester.Find(label); ok {
				t.Fatalf("unavailable config should not show %q: %q", label, tester.Texts())
			}
		}
	}
	checkReadOnly()

	server := fakeruntime.New(t)
	server.OmitConfigGet()
	a.SetEndpointForTest(server.Endpoint())
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	workspaceText(t, tester, locales.SettingsWorkspaceUnsupported())
	checkReadOnly()
	if got := server.Calls(); !reflect.DeepEqual(got, []string{protocol.MethodRuntimeHello}) {
		t.Fatalf("sent requests despite missing config.get: %v", got)
	}
}

func workspaceFixture() protocol.ConfigParams {
	return protocol.ConfigParams{
		Workspace: filepath.Join(filepath.VolumeName(os.TempDir())+string(filepath.Separator), "example", "workspace"),
		Locale:    "zh-Hans", Theme: "dark", GuardMode: "ask",
		Models:      []protocol.ConfigModel{{Provider: "example-provider", Model: "example-model"}},
		ActiveModel: "example-provider/example-model",
	}
}

func workspaceText(t *testing.T, tester *myui.Tester, text string) {
	t.Helper()
	if !tester.HasText(text) {
		t.Fatalf("missing %q in %q", text, tester.Texts())
	}
}

func workspaceClick(t *testing.T, tester *myui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
}

func workspaceNoRequest(t *testing.T, requests <-chan wizardRequest) {
	t.Helper()
	select {
	case req := <-requests:
		t.Fatalf("unexpected request %s: %s", req.Method, req.Params)
	default:
	}
}

func workspacePatch(t *testing.T, req wizardRequest, want string) {
	t.Helper()
	var patch map[string]any
	if err := json.Unmarshal(req.Params, &patch); err != nil {
		t.Fatal(err)
	}
	if expected := (map[string]any{"action": "update_general", "workspace": want}); !reflect.DeepEqual(patch, expected) {
		t.Fatalf("config.set params = %s, want %v", req.Params, expected)
	}
}
