package ui

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestSettingsGuardConfirmationAndPatch(t *testing.T) {
	original := workspaceFixture()
	original.GuardMode = "ask"
	a, requests := wizardServer(t, original, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		var p map[string]any
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &protocol.RPCError{Code: -32602, Message: err.Error()}
		}
		if !reflect.DeepEqual(p, map[string]any{"action": "update_general", "guard_mode": "auto"}) {
			return nil, &protocol.RPCError{Code: -32602, Message: "unexpected patch"}
		}
		result := original
		result.GuardMode = "auto"
		return &result, nil
	})
	s := NewSettings(a)
	s.tab, s.resourcesFor = SettingsAdvanced, a.Hello()
	updates := make(chan func(), 4)
	s.BindWindow(func(fn func()) { updates <- fn })
	t.Cleanup(s.Close)
	tester := myui.NewTester(s.View, 700, 900)
	msg := locales.In("en")
	tester.SetLocale("en")
	heading := composerControl(t, tester, msg.SettingsGuardMode())
	selector := composerControl(t, tester, msg.SettingsGuardAsk())
	detail := composerControl(t, tester, msg.SettingsGuardAskDescription())
	if selector.X <= heading.X || selector.Y >= heading.Y+heading.H || heading.Y >= selector.Y+selector.H || detail.Y < selector.Y+selector.H {
		t.Fatalf("guard layout: heading=%+v selector=%+v detail=%+v", heading, selector, detail)
	}
	chooseGuardAuto(t, tester, msg)
	workspaceNoRequest(t, requests)
	workspaceClick(t, tester, locales.ActionCancel())
	workspaceNoRequest(t, requests)
	chooseGuardAuto(t, tester, msg)
	workspaceClick(t, tester, locales.ActionContinue())
	nextWizardRequest(t, requests, protocol.MethodConfigSet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	want := original
	want.GuardMode = "auto"
	if got := a.Config(); !reflect.DeepEqual(*got, want) {
		t.Fatalf("config = %+v, want %+v", got, want)
	}
	workspaceNoRequest(t, requests)
}

func chooseGuardAuto(t *testing.T, tester *myui.Tester, msg locales.Messages) {
	t.Helper()
	workspaceClick(t, tester, msg.SettingsGuardAsk())
	chooseWizardMenuItem(t, tester, msg.SettingsGuardAuto())
}

func TestGuardRejectsInvalidAndStaleWithoutRPC(t *testing.T) {
	initial := workspaceFixture()
	initial.GuardMode = "ask"
	a, requests := wizardServer(t, initial, nil, nil)
	for _, tc := range []struct{ expected, mode string }{{"ask", "bogus"}, {"readonly", "auto"}} {
		if err := a.SetGuardMode(context.Background(), a.Hello(), tc.expected, tc.mode); err == nil {
			t.Fatalf("accepted %+v", tc)
		}
		workspaceNoRequest(t, requests)
	}
}

func TestGuardResponseMustConfirmRequestedMode(t *testing.T) {
	initial := workspaceFixture()
	initial.GuardMode = "ask"
	a, requests := wizardServer(t, initial, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		result := initial
		return &result, nil
	})
	if err := a.SetGuardMode(context.Background(), a.Hello(), "ask", "auto"); err == nil {
		t.Fatal("accepted unconfirmed mode")
	}
	nextWizardRequest(t, requests, protocol.MethodConfigSet)
	if got := a.Config().GuardMode; got != "ask" {
		t.Fatalf("cached mode = %q", got)
	}
}

func TestGuardFailureToast(t *testing.T) {
	initial := workspaceFixture()
	initial.GuardMode = "ask"
	a, requests := wizardServer(t, initial, nil, func(req wizardRequest) (*protocol.ConfigParams, *protocol.RPCError) {
		return nil, &protocol.RPCError{Code: -32602, Message: "guard rejected"}
	})
	s := NewSettings(a)
	s.tab, s.resourcesFor = SettingsAdvanced, a.Hello()
	updates := make(chan func(), 4)
	s.BindWindow(func(fn func()) { updates <- fn })
	t.Cleanup(s.Close)
	tester := myui.NewTester(s.View, 700, 900)
	tester.SetLocale("en")
	chooseGuardAuto(t, tester, locales.In("en"))
	workspaceClick(t, tester, locales.ActionContinue())
	nextWizardRequest(t, requests, protocol.MethodConfigSet)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	workspaceText(t, tester, "guard rejected")
	pos := composerControl(t, tester, locales.In("en").ToastClose())
	tab := composerControl(t, tester, locales.In("en").SettingsAdvanced())
	if pos.Y < tab.Y+tab.H || pos.Y > 100 {
		t.Fatalf("toast is not below settings tabs: tab=%+v toast=%+v", tab, pos)
	}
	workspaceClick(t, tester, locales.In("en").ToastClose())
	if tester.HasText("guard rejected") {
		t.Fatal("dismiss did not close the toast")
	}
	if a.Config().GuardMode != "ask" {
		t.Fatal("failed request changed cache")
	}
}
