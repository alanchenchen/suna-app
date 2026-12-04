package ui

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestStatusInstallLifecycle(t *testing.T) {
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	s := NewStatusScreen(a)
	changed := make(chan struct{}, 64)
	a.SetOnChange(func() {
		// Callbacks can synchronously inspect the state without deadlocking.
		_, _, _ = s.installState()
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	started, release := make(chan struct{}), make(chan struct{})
	secondStarted, secondRelease := make(chan struct{}), make(chan struct{})
	reconnecting, reconnectRelease := make(chan struct{}), make(chan struct{})
	var attempts, reconnects atomic.Int32
	var oldProgress func(app.InstallProgress)
	var firstCtx context.Context
	s.installBackend = func(ctx context.Context, progress func(app.InstallProgress)) error {
		n := attempts.Add(1)
		if n == 1 {
			firstCtx, oldProgress = ctx, progress
			deadline, ok := ctx.Deadline()
			if !ok || time.Until(deadline) < 9*time.Minute {
				t.Error("installer inherited a short request deadline")
			}
			progress(app.InstallProgress{Phase: app.InstallDownload, Downloaded: 5, Total: 10})
			close(started)
			<-release
			return errors.New("fake download failed")
		}
		close(secondStarted)
		<-secondRelease
		progress(app.InstallProgress{Phase: app.InstallDone})
		return nil
	}
	s.retryBackend = func() { reconnects.Add(1); close(reconnecting); <-reconnectRelease }
	tester := myui.NewTester(func(c *myui.Context) { s.notInstalled(c, LightTheme()) }, 720, 500)
	if err := tester.Click(locales.ActionInstall()); err != nil {
		t.Fatal(err)
	}
	waitUpdateSignal(t, started)
	// Exercise real render snapshots concurrently with repeated progress callbacks.
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 100; i++ {
			oldProgress(app.InstallProgress{Phase: app.InstallDownload, Downloaded: 5, Total: 10})
		}
	}()
	for i := 0; i < 30; i++ {
		tester.Frame()
	}
	wg.Wait()
	if !tester.HasText(locales.InstallDownloading()) || !tester.HasText("50%") || tester.HasText(locales.ActionInstall()) {
		t.Fatalf("progress not rendered: %v", tester.Texts())
	}
	s.install() // double click must not start another attempt
	if attempts.Load() != 1 || firstCtx.Err() != nil {
		t.Fatal("duplicate install or prematurely cancelled context")
	}
	close(release)
	waitStatus(t, s, changed, func(active bool, _ app.InstallProgress, err string) bool {
		return !active && err == "fake download failed"
	})
	select {
	case <-firstCtx.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("install context not cancelled")
	}
	tester.Frame()
	if !tester.HasText("fake download failed") || !tester.HasText(locales.ActionInstall()) {
		t.Fatalf("missing failure/retry: %v", tester.Texts())
	}
	if err := tester.Click(locales.ActionInstall()); err != nil {
		t.Fatal(err)
	}
	waitUpdateSignal(t, secondStarted)
	oldProgress(app.InstallProgress{Phase: app.InstallDownload, Downloaded: 9, Total: 10})
	active, p, errText := s.installState()
	if !active || p != (app.InstallProgress{}) || errText != "" {
		t.Fatalf("retry did not reset progress: %v %+v %q", active, p, errText)
	}
	close(secondRelease)
	waitUpdateSignal(t, reconnecting)
	oldProgress(app.InstallProgress{Phase: app.InstallDownload, Downloaded: 9, Total: 10})
	active, p, errText = s.installState()
	if !active || p.Phase != app.InstallDone || errText != "" || attempts.Load() != 2 || reconnects.Load() != 1 {
		t.Fatalf("incorrect success/reconnect state: %v %+v %q", active, p, errText)
	}
	s.install()
	if attempts.Load() != 2 {
		t.Fatal("install restarted during reconnect")
	}
	close(reconnectRelease)
	waitStatus(t, s, changed, func(active bool, _ app.InstallProgress, _ string) bool { return !active })
}

func waitStatus(t *testing.T, s *StatusScreen, changed <-chan struct{}, want func(bool, app.InstallProgress, string) bool) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		active, p, err := s.installState()
		if want(active, p, err) {
			return
		}
		select {
		case <-changed:
		case <-timer.C:
			t.Fatalf("timed out: %v %+v %q", active, p, err)
		}
	}
}

func TestStatusInstallReconnectsFakeRuntime(t *testing.T) {
	server := fakeruntime.New(t)
	a := app.New()
	t.Cleanup(func() { _ = a.Close() })
	a.SetEndpointForTest(server.Endpoint())
	s := NewStatusScreen(a)
	s.installBackend = func(ctx context.Context, progress func(app.InstallProgress)) error {
		progress(app.InstallProgress{Phase: app.InstallDone})
		return nil
	}
	changed := make(chan struct{}, 64)
	a.SetOnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})
	s.install()
	waitStatus(t, s, changed, func(active bool, _ app.InstallProgress, _ string) bool { return !active })
	if a.Status() != app.StatusReady {
		t.Fatalf("fake runtime not connected: %s", a.Status())
	}
}

func TestStatusProgressClampsAndResets(t *testing.T) {
	s := &StatusScreen{}
	for _, tc := range []struct {
		p    app.InstallProgress
		want string
	}{
		{app.InstallProgress{Phase: app.InstallDownload, Downloaded: -1, Total: 10}, "0%"},
		{app.InstallProgress{Phase: app.InstallDownload, Downloaded: 20, Total: 10}, "100%"},
	} {
		tester := myui.NewTester(func(c *myui.Context) { s.installProgress(c, LightTheme(), tc.p) }, 720, 500)
		if !tester.HasText(tc.want) {
			t.Fatalf("missing %s: %v", tc.want, tester.Texts())
		}
	}
}
