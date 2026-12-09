package ui

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/version"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestSettingsVersionsFollowsHello(t *testing.T) {
	a, _ := connectFake(t)
	s := NewSettings(a)
	var actions int
	var external bool
	s.SetVersionsOptions(SettingsVersionsOptions{
		Runtime: func(hello *protocol.HelloResult, msg locales.Messages) SettingsRuntimeInfo {
			if hello != a.Hello() {
				t.Fatal("Runtime options received a stale hello")
			}
			if external {
				return SettingsRuntimeInfo{Ownership: SettingsRuntimeExternal}
			}
			return SettingsRuntimeInfo{
				Ownership: SettingsRuntimeManaged, Hint: msg.StatusRuntimeInstallHint(),
				ActionLabel: msg.ActionChange(), Action: func() { actions++ },
			}
		},
	})
	tester := newVersionsTester(s)
	tester.SetLocale("zh-Hans")
	msg := locales.In("zh-Hans")
	// 托管安装不解释归属：用户不需要知道是谁装的。
	assertVersionsText(t, tester, msg.SettingsAbout(), msg.SettingsAboutApp(), msg.SettingsVersionLabel(), version.Current(),
		msg.SettingsAboutRuntime(), msg.SettingsVersionLabel(), "v0.0.0-fake", msg.StatusRuntimeInstallHint())
	if tester.HasText(msg.SettingsRuntimeManaged()) {
		t.Fatalf("managed Runtime still explained itself: %q", tester.Texts())
	}
	clickVersionAction(t, tester, msg.ActionChange())
	if actions != 1 {
		t.Fatalf("Runtime actions = %d, want 1", actions)
	}
	external = true
	tester.Frame()
	assertVersionsText(t, tester, msg.SettingsRuntimeExternal(), "v0.0.0-fake")
	if tester.HasText(msg.SettingsRuntimeManaged()) || tester.HasText(msg.ActionChange()) {
		t.Fatalf("old Runtime options still shown: %q", tester.Texts())
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	assertVersionsText(t, tester, msg.SettingsRuntimeNotConnected(), version.Current())
	if tester.HasText("v0.0.0-fake") || tester.HasText(msg.SettingsRuntimeExternal()) {
		t.Fatalf("old Runtime version or ownership still shown: %q", tester.Texts())
	}
}

func TestSettingsVersionsManualCheckFeedback(t *testing.T) {
	for _, tc := range []struct {
		name  string
		err   error
		title func(locales.Messages) string
	}{
		{"up to date", nil, locales.Messages.UpdateUpToDate},
		{"disabled", fmt.Errorf("wrapped: %w", mygo.ErrUpdatesDisabled), locales.Messages.UpdateDisabled},
		{"failure", errors.New("offline"), locales.Messages.UpdateCheckFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			u := &Updater{backend: updateBackend{check: func(ctx context.Context) (*mygo.Update, error) {
				if calls.Add(1) == 1 {
					// 静默启动检查立即返回；相同的结果只在手动检查后提示。
					return nil, tc.err
				}
				close(started)
				select {
				case <-release:
					return nil, tc.err
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}}}
			s, updates := prepareVersionsCheck(t, u, nil)
			u.Check(t.Context(), s.app.NotifyChange)
			tester := newVersionsTester(s)
			source, chinese := locales.In("en"), locales.In("zh-Hans")
			if tester.HasText(tc.title(source)) {
				t.Fatal("startup check should be silent")
			}
			clickVersionAction(t, tester, source.ActionCheckAppUpdate())
			waitUpdateSignal(t, started)
			tester.SetLocale("zh-Hans")
			assertVersionsText(t, tester, chinese.UpdateChecking(), chinese.SettingsRuntimeNotConnected())
			if b, ok := tester.AccessByRole(ui.RoleButton, chinese.ActionCheckAppUpdate()); !ok || !b.Disabled {
				t.Fatalf("manual check button should be disabled while waiting: %+v", b)
			}
			close(release)
			nextWizardUpdate(t, updates)()
			tester.Frame()
			assertVersionsText(t, tester, tc.title(chinese))
			if u.State() != UpdateIdle || calls.Load() != 2 || tester.HasText(tc.title(source)) {
				t.Fatalf("unexpected manual result: state %v, checks %d, text %q", u.State(), calls.Load(), tester.Texts())
			}
			tester.Advance(5 * time.Second)
			if tester.HasText(tc.title(chinese)) {
				t.Fatal("manual check toast did not expire")
			}
		})
	}
}

func TestSettingsVersionsHidesCheckWhenUnavailable(t *testing.T) {
	s, _ := prepareVersionsCheck(t, &Updater{backend: updateBackend{
		enabled: func() bool { return false },
	}}, nil)
	tester := newVersionsTester(s)
	msg := locales.In("en")
	assertVersionsText(t, tester, msg.UpdateDisabled())
	if b, ok := tester.AccessByRole(ui.RoleButton, msg.ActionCheckAppUpdate()); ok && !b.Disabled {
		t.Fatalf("check button should not be offered: %+v", b)
	}
}

func TestSettingsVersionsReusesStartupOfferAndInstall(t *testing.T) {
	started, release, relaunched := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var checks atomic.Int32
	offer := &mygo.Update{Version: "42.0.0"}
	u := &Updater{backend: updateBackend{
		check: func(ctx context.Context) (*mygo.Update, error) {
			if checks.Add(1) != 1 {
				t.Error("unexpected second update check")
				return nil, errors.New("unexpected second check")
			}
			close(started)
			select {
			case <-release:
				return offer, nil
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		},
		install: func(_ context.Context, got *mygo.Update, _ func(int64, int64)) error {
			if got != offer {
				t.Error("installation did not use the shared offer")
			}
			return nil
		},
		relaunch: func(...string) { close(relaunched) },
	}}
	s, updates := prepareVersionsCheck(t, u, nil)
	screen := NewScreen(s.app, LightTheme())
	screen.updater = u
	s.SetVersionsOptions(screen.SettingsVersions())
	screen.CheckUpdate()
	waitUpdateSignal(t, started)
	tester := newVersionsTester(s)
	msg := locales.In("en")
	assertVersionsText(t, tester, msg.UpdateChecking())
	clickVersionAction(t, tester, msg.ActionCheckAppUpdate())
	close(release)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	assertVersionsText(t, tester, msg.UpdateAvailable(offer.Version), msg.ActionInstallRestart())
	main := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, screen.installUpdate) }, 520, 100)
	assertVersionsText(t, main, msg.UpdateAvailable(offer.Version), msg.ActionInstallRestart())
	clickVersionAction(t, tester, msg.ActionInstallRestart())
	waitUpdateSignal(t, relaunched)
	if checks.Load() != 1 || u.State() != UpdateRestarting {
		t.Fatalf("shared update state = %v, checks = %d", u.State(), checks.Load())
	}
}

func TestSettingsVersionsJoinsStartupCheckWithoutOffer(t *testing.T) {
	started, release, startupDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	u := &Updater{backend: updateBackend{check: func(ctx context.Context) (*mygo.Update, error) {
		if calls.Add(1) != 1 {
			return nil, errors.New("unexpected second check")
		}
		close(started)
		select {
		case <-release:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}}
	s, updates := prepareVersionsCheck(t, u, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		u.Check(ctx, s.app.NotifyChange)
		close(startupDone)
	}()
	waitUpdateSignal(t, started)
	tester := newVersionsTester(s)
	msg := locales.In("en")
	clickVersionAction(t, tester, msg.ActionCheckAppUpdate())
	close(release)
	waitUpdateSignal(t, startupDone)
	nextWizardUpdate(t, updates)()
	tester.Frame()
	assertVersionsText(t, tester, msg.UpdateUpToDate())
	if calls.Load() != 1 {
		t.Fatalf("update backend checked %d times, want 1", calls.Load())
	}
}

func TestSettingsVersionsCloseCancelsManualCheck(t *testing.T) {
	started := make(chan struct{})
	u := &Updater{backend: updateBackend{check: func(ctx context.Context) (*mygo.Update, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}}
	s, updates := prepareVersionsCheck(t, u, nil)
	tester := newVersionsTester(s)
	msg := locales.In("en")
	clickVersionAction(t, tester, msg.ActionCheckAppUpdate())
	waitUpdateSignal(t, started)
	s.Close()
	nextWizardUpdate(t, updates)()
	tester.Frame()
	if u.State() != UpdateIdle || tester.HasText(msg.UpdateCheckFailed()) {
		t.Fatalf("closed settings showed a stale result: state %v, text %q", u.State(), tester.Texts())
	}
}

func prepareVersionsCheck(t *testing.T, u *Updater, install func()) (*Settings, <-chan func()) {
	t.Helper()
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	s := NewSettings(a)
	t.Cleanup(s.Close)
	s.SetVersionsOptions(SettingsVersionsOptions{Updater: u, InstallAppUpdate: install})
	updates := make(chan func(), 1)
	s.BindWindow(func(apply func()) { updates <- apply })
	return s, updates
}

func newVersionsTester(s *Settings) *ui.Tester {
	// 版本与更新在关于页。
	s.tab = SettingsAbout
	return ui.NewTesterWith(s.View, 420, 480, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
}

func assertVersionsText(t *testing.T, tester *ui.Tester, texts ...string) {
	t.Helper()
	for _, text := range texts {
		if !tester.HasText(text) {
			t.Errorf("missing %q in %q", text, tester.Texts())
		}
	}
}

func clickVersionAction(t *testing.T, tester *ui.Tester, label string) {
	t.Helper()
	if err := tester.Click(label); err != nil {
		t.Fatal(err)
	}
}
