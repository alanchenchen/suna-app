package ui

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func waitUpdateSignal(t *testing.T, ch <-chan struct{}) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for updater")
	}
}

func TestUpdaterScreenLifecycle(t *testing.T) {
	checkStarted, checkRelease := make(chan struct{}), make(chan struct{})
	installStarted, installRelease := make(chan struct{}), make(chan struct{})
	var checks, installs atomic.Int32
	relaunches := make(chan []string, 2)
	offer := &mygo.Update{Version: "2.0.0", Notes: "notes"}
	u := &Updater{backend: updateBackend{
		check: func(ctx context.Context) (*mygo.Update, string, error) {
			checks.Add(1)
			close(checkStarted)
			select {
			case <-ctx.Done():
				return nil, "", ctx.Err()
			case <-checkRelease:
				return offer, "v8.0.0", ctx.Err()
			}
		},
		install: func(ctx context.Context, got *mygo.Update, progress func(int64, int64)) error {
			if got != offer {
				t.Error("incorrect update offered for install")
			}
			if installs.Add(1) == 1 {
				close(installStarted)
				progress(5, 10)
				select {
				case <-ctx.Done():
					return ctx.Err()
				case <-installRelease:
					return errors.New("fake install failure")
				}
			}
			if err := ctx.Err(); err != nil {
				return err
			}
			progress(10, 10)
			return nil
		},
		relaunch: func(args ...string) { relaunches <- args },
	}}
	a := app.New()
	s := NewScreen(a, LightTheme())
	s.updater = u
	changed := make(chan struct{}, 32)
	// Reentrant getters verify notifications are never invoked under the lock.
	a.SetOnChange(func() { _ = u.State(); _ = u.Version(); _ = u.Progress(); _ = u.Error(); changed <- struct{}{} })

	s.CheckUpdate()
	waitUpdateSignal(t, checkStarted)
	// CheckUpdate has returned, but its backend context must still be live.
	u.Check(context.Background(), nil)
	if u.State() != UpdateChecking {
		t.Fatal("expected checking")
	}
	close(checkRelease)
	waitForUpdateState(t, u, changed, UpdateAvailable)
	if u.Version() != "2.0.0" || u.snapshot().runtimeHint != "v8.0.0" || checks.Load() != 1 {
		t.Fatal("incorrect offer, missing hint, or duplicate check")
	}

	s.installUpdate()
	waitUpdateSignal(t, installStarted)
	if _, ok := u.beginInstall(); ok {
		t.Fatal("accepted duplicate install")
	}
	if u.State() != UpdateDownloading || u.Progress() != 0.5 {
		t.Fatal("expected download progress")
	}
	close(installRelease)
	waitForUpdateState(t, u, changed, UpdateFailed)
	if u.Error() != "fake install failure" || installs.Load() != 1 || len(relaunches) != 0 {
		t.Fatal("failure was not preserved")
	}

	tester := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, func() {}) }, 720, 100)
	for _, text := range []string{locales.UpdateAvailable("2.0.0") + " · " + locales.McpError(), locales.ActionRetry()} {
		if !tester.HasText(text) {
			t.Fatalf("failed banner missing %q: %v", text, tester.Texts())
		}
	}
	s.installUpdate()
	waitForUpdateState(t, u, changed, UpdateRestarting)
	// Restarting is published before relaunch; synchronize on backend completion.
	select {
	case args := <-relaunches:
		if len(args) != 1 || args[0] != "--suna-app-update=2.0.0" {
			t.Fatalf("relaunch args = %q, want App version only", args)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("missing relaunch")
	}
	if installs.Load() != 2 || u.Error() != "" || u.Progress() != 1 {
		t.Fatal("retry did not complete cleanly")
	}
}

func TestUpdateQuitRechecksTaskAndKeepsDownloadedUpdate(t *testing.T) {
	a := readyApp()
	s := NewScreen(a, LightTheme())
	u := s.updater
	u.update = &mygo.Update{Version: "2.0.0"}
	u.state = UpdateReady
	restarts := 0
	u.backend.relaunch = func(...string) { restarts++ }
	u.backend.install = func(context.Context, *mygo.Update, func(int64, int64)) error {
		t.Fatal("an already downloaded update must not be downloaded again")
		return nil
	}
	s.installUpdate()
	if !u.blocksNewWork() || restarts != 1 {
		t.Fatal("quit was not queued with new work blocked")
	}
	s.submit("must not start during relaunch")
	if s.composer.busy() {
		t.Fatal("queued relaunch accepted a new message")
	}
	a.Timeline().HandleNotification(protocol.Notification{Method: protocol.NotifyAgentRun,
		Params: []byte(`{"run_id":"r1","state":"running","can_control":true}`)})
	if s.AllowUpdateQuit() {
		t.Fatal("quit was not vetoed after this client gained a task")
	}
	s.UpdateQuitCanceled()
	if u.State() != UpdateReady || u.blocksNewWork() {
		t.Fatal("veto did not restore the already downloaded update")
	}
	a.Timeline().HandleNotification(protocol.Notification{Method: protocol.NotifyAgentRun,
		Params: []byte(`{"run_id":"r1","state":"running","can_control":false}`)})
	s.installUpdate()
	if restarts != 2 || !s.AllowUpdateQuit() {
		t.Fatal("observing a task must not prevent App restart")
	}
}

func waitForUpdateState(t *testing.T, u *Updater, changed <-chan struct{}, want UpdateState) {
	t.Helper()
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for u.State() != want {
		select {
		case <-changed:
		case <-timer.C:
			t.Fatalf("state = %v, want %v", u.State(), want)
		}
	}
}

func TestUpdaterSilentChecksAndConcurrentReads(t *testing.T) {
	for _, err := range []error{nil, mygo.ErrUpdatesDisabled, errors.New("offline")} {
		u := &Updater{backend: updateBackend{check: func(context.Context) (*mygo.Update, string, error) { return nil, "", err }}}
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Go(func() {
				for j := 0; j < 100; j++ {
					u.Check(context.Background(), nil)
					_ = u.snapshot()
				}
			})
		}
		wg.Wait()
		if u.State() != UpdateIdle {
			t.Fatalf("check error %v: state %v", err, u.State())
		}
	}
}
