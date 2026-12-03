package ui

import (
	"bytes"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestSettingsToastOverlayAndTiming(t *testing.T) {
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	s := NewSettings(a)
	t.Cleanup(s.Close)
	tester := myui.NewTesterWith(s.View, 300, 480, myui.TesterOptions{Preferences: myui.Preferences{ReduceMotion: true}})
	tester.SetLocale("en")
	msg := locales.In("en")
	tab := composerControl(t, tester, msg.SettingsGeneral())
	before := composerControl(t, tester, msg.SettingsLanguage())
	s.saved = true
	tester.Frame()
	close := composerControl(t, tester, msg.ToastClose())
	if close.Y < tab.Y+tab.H || close.X < 0 || close.X+close.W > 300 {
		t.Fatalf("toast overlaps tabs or overflows: tab=%+v close=%+v", tab, close)
	}
	if after := composerControl(t, tester, msg.SettingsLanguage()); before != after {
		t.Fatalf("toast shifted content: before=%+v after=%+v", before, after)
	}
	tester.Advance(1900 * time.Millisecond)
	if !tester.HasText(msg.SettingsUpdated()) {
		t.Fatal("success disappeared too early")
	}
	tester.Advance(200 * time.Millisecond)
	if tester.HasText(msg.SettingsUpdated()) {
		t.Fatal("success did not expire near 2s")
	}

	s.err = "A long error message that should wrap and remain readable inside a narrow settings window rather than push the dismiss control outside the window."
	tester.Frame()
	close = composerControl(t, tester, msg.ToastClose())
	if close.X < 0 || close.X+close.W > 300 || close.Y < tab.Y+tab.H {
		t.Fatalf("error toast does not fit: %+v", close)
	}
	tester.Advance(3 * time.Second)
	if !tester.HasText("A long error message") {
		t.Fatal("error disappeared too early")
	}
	workspaceClick(t, tester, msg.ToastClose())
	if tester.HasText("A long error message") {
		t.Fatal("error dismiss failed")
	}
}

func TestTopToastNeutralAndCallerPlacement(t *testing.T) {
	for _, theme := range []Theme{LightTheme(), DarkTheme()} {
		var images [][]byte
		for _, kind := range []string{"success", "error"} {
			first := true
			tester := myui.NewTesterWith(func(c *myui.Context) {
				c.SetTheme(mygoTheme(theme))
				if first {
					c.AddToast(settingsToast("feedback", "same feedback", kind))
					first = false
				}
				topToasts(c, theme, 90) // chat supplies its own title-bar margin
			}, 300, 300, myui.TesterOptions{Preferences: myui.Preferences{ReduceMotion: true}})
			close := composerControl(t, tester, locales.In("en").ToastClose())
			if close.Y < 90 {
				t.Fatalf("caller top margin ignored: %+v", close)
			}
			images = append(images, append([]byte(nil), tester.Image().Pix...))
		}
		if !bytes.Equal(images[0], images[1]) {
			t.Fatal("success and error toast styling differs")
		}
	}
}

func TestWizardErrorToastTimeoutAndDismiss(t *testing.T) {
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	w := NewModelWizard(a)
	w.err = "wizard failure"
	tester := myui.NewTesterWith(w.View, 300, 480, myui.TesterOptions{Preferences: myui.Preferences{ReduceMotion: true}})
	tester.SetLocale("en")
	tester.Advance(3 * time.Second)
	if !tester.HasText("wizard failure") {
		t.Fatal("wizard error disappeared too early")
	}
	workspaceClick(t, tester, locales.In("en").ToastClose())
	if tester.HasText("wizard failure") {
		t.Fatal("wizard error dismiss failed")
	}
	tester.Frame()
	if tester.HasText("wizard failure") {
		t.Fatal("wizard error reappeared after dismiss")
	}
}
