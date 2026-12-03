package app

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/internal/version"
)

const updateTestPID = 1234
const testPairedRuntimeTag = "v3.0.0"

type updateTestProcess struct {
	exited     atomic.Bool
	closed     atomic.Bool
	wrongImage atomic.Bool
	wait       func(context.Context) error
	probe      error
}

func (p *updateTestProcess) MatchesExecutable(_ string, selected os.FileInfo) bool {
	return selected != nil && !p.closed.Load() && !p.exited.Load() && !p.wrongImage.Load() && p.probe == nil
}

func (p *updateTestProcess) Exited() (bool, error)          { return p.exited.Load(), p.probe }
func (p *updateTestProcess) Wait(ctx context.Context) error { return p.wait(ctx) }
func (p *updateTestProcess) Close()                         { p.closed.Store(true) }

type updateTestServer struct {
	endpoint      string
	mu            sync.Mutex
	calls         []string
	version       string
	clientVersion string
	methods       []string
	status        any
	sessions      any
	disconnects   chan struct{}
	watchCalls    chan string
	blockMethod   string
	unblock       chan struct{}
}

func newUpdateTestServer(t *testing.T) *updateTestServer {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &updateTestServer{
		endpoint: ln.Addr().String(), version: "v0.0.1",
		methods:     append(slices.Clone(protocol.RequiredMethods), protocol.MethodDaemonStatus),
		status:      protocol.DaemonStatusResult{State: protocol.DaemonReady, PID: updateTestPID, Connections: 1, AgentStatus: "idle"},
		sessions:    protocol.SessionListResult{Sessions: []protocol.SessionInfo{{ID: "selected", Status: protocol.SessionStatusIdle, ClientCount: 1}}},
		disconnects: make(chan struct{}, 8), watchCalls: make(chan string, 32), unblock: make(chan struct{}),
	}
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			wg.Go(func() { s.serve(t.Context(), conn) })
		}
	})
	t.Cleanup(func() { _ = ln.Close(); wg.Wait() })
	return s
}

func (s *updateTestServer) serve(ctx context.Context, conn net.Conn) {
	defer func() { _ = conn.Close(); s.disconnects <- struct{}{} }()
	reader, writer := json.NewDecoder(conn), json.NewEncoder(conn)
	for {
		var req struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if reader.Decode(&req) != nil {
			return
		}
		s.mu.Lock()
		s.calls = append(s.calls, req.Method)
		var result any
		switch req.Method {
		case protocol.MethodRuntimeHello:
			var params struct {
				Client struct{ Version string } `json:"client"`
			}
			_ = json.Unmarshal(req.Params, &params)
			s.clientVersion = params.Client.Version
			result = protocol.HelloResult{RuntimeVersion: s.version, Transport: "tcp", Catalog: protocol.Catalog{Methods: s.methods}}
		case protocol.MethodSessionCreate, protocol.MethodSessionAttach:
			result = protocol.SessionSnapshot{Session: protocol.SessionInfo{ID: "selected", Status: protocol.SessionStatusIdle, ClientCount: 1}}
		case protocol.MethodSessionList:
			result = s.sessions
		case protocol.MethodDaemonStatus:
			result = s.status
		}
		block := s.blockMethod == req.Method
		s.mu.Unlock()
		s.watchCalls <- req.Method
		if block {
			select {
			case <-s.unblock:
			case <-ctx.Done():
				return
			}
		}
		if writer.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}) != nil {
			return
		}
	}
}

func (s *updateTestServer) recordedCalls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

func fakeManagedUpdateApp(t *testing.T, s *updateTestServer, p *updateTestProcess, pid int) (*App, string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	name := "suna"
	if goruntime.GOOS == "windows" {
		name += ".exe"
	}
	binary := filepath.Join(home, ".suna", name)
	if err := os.Mkdir(filepath.Dir(binary), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, []byte("fake managed binary; never executed"), 0o600); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.pairedRuntimeTag = testPairedRuntimeTag
	t.Cleanup(func() { _ = a.Close() })
	a.discoverRuntime = func() string { return binary }
	a.launchRuntime = func(_ context.Context, selected string) (runtime.ServeResult, error) {
		if selected != binary {
			t.Errorf("launched external binary %q", selected)
		}
		return runtime.ServeResult{PID: pid, Status: "ready", TCPEndpoint: s.endpoint}, nil
	}
	a.observeRuntime = func(got int) (runtimeProcess, error) {
		if got != pid {
			t.Errorf("observed PID %d, want %d", got, pid)
		}
		// 真实重连会打开新观察资源，不复用已关闭的 handle。
		if p.closed.Load() {
			return &updateTestProcess{}, nil
		}
		return p, nil
	}
	a.readRuntimeVersion = func(_ context.Context, selected string) (string, error) {
		if selected != binary {
			t.Errorf("probed external binary %q", selected)
		}
		return "v0.0.1", nil
	}
	a.installUpdate = func(context.Context, func(runtime.InstallProgress), func() error) error {
		t.Error("unexpected installer call")
		return errors.New("unexpected update")
	}
	return a, binary
}

func connectUpdateTest(t *testing.T, a *App, selectChat bool) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if selectChat {
		if err := a.NewChat(ctx, t.TempDir()); err != nil {
			t.Fatal(err)
		}
	}
	return ctx
}

func TestManagedRuntimeUpdateWaitsForExitAndRestoresSelection(t *testing.T) {
	s := newUpdateTestServer(t)
	p := &updateTestProcess{}
	a, _ := fakeManagedUpdateApp(t, s, p, updateTestPID)
	ctx := connectUpdateTest(t, a, true)
	if !a.CanUpdateRuntime() || !a.RuntimeManagedDaemonVerified() {
		t.Fatal("verified managed update is not offered")
	}
	s.mu.Lock()
	clientVersion := s.clientVersion
	s.mu.Unlock()
	if clientVersion != version.Current() {
		t.Fatalf("hello client version = %q, want %q", clientVersion, version.Current())
	}
	old := a.Control()
	p.wait = func(ctx context.Context) error {
		if a.RuntimeUpdate().Phase != RuntimeUpdateWaiting || a.Control() != nil || a.CurrentSessionID() != "selected" {
			t.Fatal("App did not quiesce while preserving selection")
		}
		if a.CanUpdateRuntime() || !errors.Is(a.UpdateRuntime(ctx), ErrRuntimeUpdateBusy) {
			t.Fatal("concurrent update permitted")
		}
		if len(a.gate) != 1 {
			t.Fatal("gate not held while waiting")
		}
		select {
		case <-s.disconnects:
		case <-ctx.Done():
			return ctx.Err()
		}
		p.exited.Store(true)
		return nil
	}
	var installs int
	a.installUpdate = func(_ context.Context, progress func(runtime.InstallProgress), beforeReplace func() error) error {
		progress(runtime.InstallProgress{Phase: runtime.InstallVerify})
		if state := a.RuntimeUpdate(); state.Phase != RuntimeUpdateInstalling || state.Install.Phase != runtime.InstallVerify {
			t.Fatalf("progress = %+v", state)
		}
		if p.exited.Load() || a.Control() != old || a.Status() != StatusReady || a.CurrentSessionID() != "selected" || connectionClosed(a.conn) {
			t.Fatal("staging disturbed the connection")
		}
		if err := beforeReplace(); err != nil {
			return err
		}
		if !p.exited.Load() {
			t.Fatal("replacement was permitted before exit")
		}
		installs++
		a.readRuntimeVersion = func(context.Context, string) (string, error) { return testPairedRuntimeTag, nil }
		s.mu.Lock()
		s.version = testPairedRuntimeTag
		s.mu.Unlock()
		return nil
	}
	if err := a.UpdateRuntime(ctx); err != nil {
		t.Fatal(err)
	}
	if installs != 1 || a.Status() != StatusReady || a.CurrentSessionID() != "selected" || a.Control() == old || !p.closed.Load() || a.RuntimeUpdate().Phase != "" {
		t.Fatal("update failed to publish a fresh connection and retain selection")
	}
	if a.RuntimeUpgradeAvailable() || a.CanUpdateRuntime() || !a.RuntimeManaged() || !a.RuntimeManagedDaemonVerified() {
		t.Fatal("updated Runtime still offers an upgrade")
	}
	want := []string{
		protocol.MethodRuntimeHello, protocol.MethodDaemonStatus, protocol.MethodSessionCreate,
		protocol.MethodSessionList, protocol.MethodDaemonStatus,
		protocol.MethodRuntimeHello, protocol.MethodSessionList, protocol.MethodSessionAttach, protocol.MethodDaemonStatus,
	}
	if got := s.recordedCalls(); !slices.Equal(got, want) {
		t.Fatalf("calls = %v, want %v", got, want)
	}
}

func TestManagedRuntimeUpdateDefersAndReconnects(t *testing.T) {
	for _, tc := range []string{"timeout", "canceled", "target changed during exit", "replace failure", "wrong reconnect version"} {
		t.Run(tc, func(t *testing.T) {
			s := newUpdateTestServer(t)
			p := &updateTestProcess{}
			a, binary := fakeManagedUpdateApp(t, s, p, updateTestPID)
			ctx := connectUpdateTest(t, a, true)
			ctx, cancel := context.WithCancel(ctx)
			defer cancel()
			installErr := errors.New("fake installer failed")
			a.updateExitLimit = 10 * time.Millisecond
			p.wait = func(ctx context.Context) error {
				switch tc {
				case "canceled":
					cancel()
					<-ctx.Done()
					return ctx.Err()
				case "timeout":
					<-ctx.Done()
					return ctx.Err()
				case "target changed during exit":
					if err := os.WriteFile(binary, []byte("changed"), 0o600); err != nil {
						t.Fatal(err)
					}
					p.exited.Store(true)
					return nil
				default:
					p.exited.Store(true)
					return nil
				}
			}
			want := ErrRuntimeUpdateDeferred
			switch tc {
			case "replace failure":
				want = installErr
			case "target changed during exit":
				want = ErrRuntimeUpdateUnavailable
			}
			a.installUpdate = func(_ context.Context, _ func(runtime.InstallProgress), beforeReplace func() error) error {
				if err := beforeReplace(); err != nil {
					return err
				}
				switch tc {
				case "replace failure":
					return installErr
				case "wrong reconnect version":
					return nil
				default:
					t.Fatal("replacement allowed without safety checks passing")
					return nil
				}
			}
			err := a.UpdateRuntime(ctx)
			if tc == "wrong reconnect version" {
				if err == nil || a.Status() != StatusFailed || a.Hello() != nil {
					t.Fatalf("wrong version was accepted: status=%v error=%v", a.Status(), err)
				}
			} else if !errors.Is(err, want) || a.Status() != StatusReady {
				t.Fatalf("update = %v, status=%v; want %v and ready", err, a.Status(), want)
			}
			if a.CurrentSessionID() != "selected" || a.RuntimeUpdate().Phase != "" {
				t.Fatal("failure did not preserve selection or clear progress")
			}
		})
	}
}

func TestManagedRuntimeUpdateRefusesUnsafeState(t *testing.T) {
	for _, tc := range []string{"clients", "session clients", "running", "interaction", "missing session state", "PID changed during staging", "image changed during staging", "missing capability", "external now selected", "changed managed file", "inflight", "became busy during staging"} {
		t.Run(tc, func(t *testing.T) {
			s := newUpdateTestServer(t)
			p := &updateTestProcess{}
			a, binary := fakeManagedUpdateApp(t, s, p, updateTestPID)
			s.mu.Lock()
			want := ErrRuntimeUpdateUnavailable
			switch tc {
			case "clients":
				status := s.status.(protocol.DaemonStatusResult)
				status.Connections = 2
				s.status = status
				want = ErrRuntimeUpdateBusy
			case "session clients":
				list := s.sessions.(protocol.SessionListResult)
				list.Sessions[0].ClientCount = 2
				s.sessions = list
				want = ErrRuntimeUpdateBusy
			case "interaction":
				want = ErrRuntimeUpdateBusy
			case "running":
				list := s.sessions.(protocol.SessionListResult)
				list.Sessions = append(list.Sessions, protocol.SessionInfo{ID: "other", Status: protocol.SessionStatusRunning})
				s.sessions = list
				want = ErrRuntimeUpdateBusy
			case "missing session state":
				s.sessions = map[string]any{"sessions": []map[string]any{{"id": "selected", "status": "idle"}}}
			case "missing capability":
				s.methods = slices.Clone(protocol.RequiredMethods)
			case "inflight":
				s.blockMethod = protocol.MethodAgentSendMessage
				want = ErrRuntimeUpdateBusy
			case "became busy during staging":
				want = ErrRuntimeUpdateBusy
			}
			s.mu.Unlock()
			ctx := connectUpdateTest(t, a, true)
			if tc == "external now selected" {
				a.discoverRuntime = func() string { return filepath.Join(t.TempDir(), "external") }
			}
			if tc == "changed managed file" {
				if err := os.WriteFile(binary, []byte("changed"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if tc == "interaction" {
				a.Timeline().HandleNotification(protocol.Notification{
					Method: protocol.NotifyAgentAskUser, Params: json.RawMessage(`{"id":"pending","session_id":"selected"}`),
				})
			}
			old, oldConn := a.Control(), a.conn
			if tc != "missing capability" && tc != "external now selected" && tc != "changed managed file" && tc != "interaction" {
				a.installUpdate = func(_ context.Context, progress func(runtime.InstallProgress), beforeReplace func() error) error {
					progress(runtime.InstallProgress{Phase: runtime.InstallUnpack})
					switch tc {
					case "image changed during staging":
						p.wrongImage.Store(true)
					case "PID changed during staging", "became busy during staging":
						s.mu.Lock()
						status := s.status.(protocol.DaemonStatusResult)
						if tc == "PID changed during staging" {
							status.PID++
						} else {
							status.Connections = 2
						}
						s.status = status
						s.mu.Unlock()
					}
					if err := beforeReplace(); err != nil {
						return err
					}
					t.Fatal("unsafe replacement allowed")
					return nil
				}
			}
			if tc == "inflight" {
				done := make(chan error, 1)
				go func() { done <- old.Send(ctx, "test", []protocol.MessagePart{{Type: "text", Text: "fake"}}) }()
				defer func() { close(s.unblock); <-done }()
				for {
					select {
					case method := <-s.watchCalls:
						if method != s.blockMethod {
							continue
						}
					case <-ctx.Done():
						t.Fatal("request did not reach fake Runtime")
					}
					break
				}
			}
			if err := a.UpdateRuntime(ctx); !errors.Is(err, want) {
				t.Fatalf("update = %v, want %v", err, want)
			}
			if a.Control() != old || a.conn != oldConn || connectionClosed(oldConn) || a.Status() != StatusReady || a.CurrentSessionID() != "selected" || p.closed.Load() {
				t.Fatal("refused update disturbed the connection")
			}
		})
	}
}

func TestIncompatibleUpdateRequiresKnownExit(t *testing.T) {
	for _, tc := range []string{"still running", "no PID", "unobservable", "external exits", "already exited", "exited", "unsupported startup"} {
		t.Run(tc, func(t *testing.T) {
			s := newUpdateTestServer(t)
			s.methods = nil // Dial rejects hello and closes the temporary socket.
			exit := make(chan struct{})
			p := &updateTestProcess{wait: func(ctx context.Context) error {
				select {
				case <-exit:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}}
			pid := updateTestPID
			if tc == "no PID" {
				pid = 0
			}
			switch tc {
			case "unobservable":
				p.probe = errors.New("permission denied")
			case "external exits":
				p.wrongImage.Store(true)
			case "already exited":
				p.exited.Store(true)
			}
			a, _ := fakeManagedUpdateApp(t, s, p, pid)
			if tc == "unsupported startup" {
				a.launchRuntime = func(context.Context, string) (runtime.ServeResult, error) {
					return runtime.ServeResult{}, &runtime.Error{Kind: runtime.ErrIncompatible, Err: errors.New("unsupported startup response")}
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := a.Connect(ctx); err == nil || a.Status() != StatusIncompatible || !a.RuntimeManaged() {
				t.Fatalf("incompatible identity was not recorded: status=%v err=%v", a.Status(), err)
			}
			verified := tc == "still running" || tc == "exited"
			if a.RuntimeManagedDaemonVerified() != verified {
				t.Fatal("unexpected incompatible daemon verification state")
			}
			if tc == "external exits" {
				p.exited.Store(true)
				close(exit)
				if a.selection.cancelExit != nil {
					t.Fatal("started exit watcher for unverified executable")
				}
			}
			if a.CanUpdateRuntime() {
				t.Fatal("offered update without observed exit of verified daemon")
			}
			if tc != "exited" {
				if err := a.UpdateRuntime(ctx); !errors.Is(err, ErrRuntimeUpdateUnavailable) {
					t.Fatalf("unsafe incompatible update = %v", err)
				}
				return
			}
			changed := make(chan struct{}, 1)
			a.SetOnChange(func() {
				if a.CanUpdateRuntime() {
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			})
			p.exited.Store(true)
			close(exit)
			select {
			case <-changed:
			case <-ctx.Done():
				t.Fatal("known exited daemon did not enable update")
			}
			installErr := errors.New("fake incompatible update failed")
			a.installUpdate = func(context.Context, func(runtime.InstallProgress), func() error) error { return installErr }
			if err := a.UpdateRuntime(ctx); !errors.Is(err, installErr) || !a.CanUpdateRuntime() || len(s.recordedCalls()) != 1 {
				t.Fatalf("failed incompatible update started old Runtime or lost exit proof: %v", err)
			}
			a.installUpdate = func(_ context.Context, _ func(runtime.InstallProgress), beforeReplace func() error) error {
				if err := beforeReplace(); err != nil {
					return err
				}
				s.mu.Lock()
				s.methods = slices.Clone(protocol.RequiredMethods)
				s.version = testPairedRuntimeTag
				s.mu.Unlock()
				return nil
			}
			if err := a.UpdateRuntime(ctx); err != nil || a.Status() != StatusReady {
				t.Fatalf("after proven exit: status=%v, err=%v", a.Status(), err)
			}
		})
	}
}

func TestManagedSelectionDoesNotProveConnectedDaemon(t *testing.T) {
	for _, tc := range []string{"OS image mismatch", "OS image unknown", "RPC PID mismatch", "RPC PID missing", "RPC status unsupported"} {
		t.Run(tc, func(t *testing.T) {
			s := newUpdateTestServer(t)
			p := &updateTestProcess{}
			status := s.status.(protocol.DaemonStatusResult)
			switch tc {
			case "OS image mismatch":
				p.wrongImage.Store(true) // RPC would report the Launch PID, but its image is external.
			case "OS image unknown":
				p.probe = errors.New("permission denied")
			case "RPC PID mismatch":
				status.PID++
			case "RPC PID missing":
				status.PID = 0
			case "RPC status unsupported":
				s.methods = slices.Clone(protocol.RequiredMethods)
			}
			s.status = status
			a, _ := fakeManagedUpdateApp(t, s, p, updateTestPID)
			ctx := connectUpdateTest(t, a, true)
			if !a.RuntimeManaged() || a.RuntimeUpgradeAvailable() || a.RuntimeManagedDaemonVerified() || a.CanUpdateRuntime() {
				t.Fatal("selected managed file was conflated with daemon identity")
			}
			old := a.conn
			if err := a.UpdateRuntime(ctx); !errors.Is(err, ErrRuntimeUpdateUnavailable) {
				t.Fatalf("unverified daemon update = %v", err)
			}
			if a.Status() != StatusReady || a.conn != old || connectionClosed(old) || a.CurrentSessionID() != "selected" {
				t.Fatal("unverified daemon could not serve the compatible connection")
			}
		})
	}
}

func TestManagedRuntimeUpdateCannotAdoptExternalSelection(t *testing.T) {
	s := newUpdateTestServer(t)
	p := &updateTestProcess{}
	a, binary := fakeManagedUpdateApp(t, s, p, updateTestPID)
	external := filepath.Join(t.TempDir(), "external")
	a.discoverRuntime = func() string { return external }
	a.launchRuntime = func(context.Context, string) (runtime.ServeResult, error) {
		return runtime.ServeResult{PID: updateTestPID, TCPEndpoint: s.endpoint}, nil
	}
	ctx := connectUpdateTest(t, a, false)
	a.discoverRuntime = func() string { return binary }
	if a.RuntimeManaged() || a.RuntimeManagedDaemonVerified() || a.RuntimeUpgradeAvailable() || a.CanUpdateRuntime() || !errors.Is(a.UpdateRuntime(ctx), ErrRuntimeUpdateUnavailable) {
		t.Fatal("discovery changed ownership of the already connected Runtime")
	}
}

func TestManagedPairingUsesRunningVersionWithoutCLIProbe(t *testing.T) {
	for _, tc := range []struct {
		name, hello string
		want        bool
	}{
		{"older", "v0.0.1", true},
		{"same", testPairedRuntimeTag, false},
		{"newer", "v999.0.0", false},
		{"unknown", "dev", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newUpdateTestServer(t)
			s.version = tc.hello
			p := &updateTestProcess{}
			a, binary := fakeManagedUpdateApp(t, s, p, updateTestPID)
			a.readRuntimeVersion = func(context.Context, string) (string, error) {
				t.Error("compatible connection should use the handshake version")
				return "", nil
			}
			ctx := connectUpdateTest(t, a, false)
			if err := os.Remove(binary); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if !a.RuntimeManagedDaemonVerified() || a.RuntimeNeedsCompanion(testPairedRuntimeTag) != tc.want || a.CanUpdateRuntime() != tc.want {
					t.Fatal("managed pairing did not use the running version")
				}
			}
			if got := a.RuntimeNeedsCompanion("v1000.0.0"); got != (tc.hello != "dev") {
				t.Fatalf("offer comparison = %t for %s", got, tc.hello)
			}
			if a.RuntimeNeedsCompanion("v1000.0.0-rc.1") {
				t.Fatal("invalid release hint accepted")
			}
			old := a.conn
			if err := a.UpdateRuntime(ctx); !errors.Is(err, ErrRuntimeUpdateUnavailable) || a.conn != old || connectionClosed(old) {
				t.Fatalf("update with missing target = %v or disturbed the connection", err)
			}
		})
	}
}

func TestManagedRuntimeUpdateStagingFailureKeepsConnection(t *testing.T) {
	for _, reason := range []string{"download failed", "fresh disk version is newer"} {
		t.Run(reason, func(t *testing.T) {
			s := newUpdateTestServer(t)
			p := &updateTestProcess{}
			a, binary := fakeManagedUpdateApp(t, s, p, updateTestPID)
			ctx := connectUpdateTest(t, a, true)
			old, oldConn := a.Control(), a.conn
			stageErr := errors.New(reason)
			a.installUpdate = func(_ context.Context, progress func(runtime.InstallProgress), _ func() error) error {
				progress(runtime.InstallProgress{Phase: runtime.InstallDownload})
				return stageErr
			}
			if err := a.UpdateRuntime(ctx); !errors.Is(err, stageErr) {
				t.Fatalf("update = %v, want %v", err, stageErr)
			}
			if a.Control() != old || a.conn != oldConn || connectionClosed(oldConn) || a.Status() != StatusReady ||
				a.CurrentSessionID() != "selected" || p.closed.Load() || !a.CanUpdateRuntime() {
				t.Fatal("staging failure disturbed the connection or selection")
			}
			wantCalls := []string{protocol.MethodRuntimeHello, protocol.MethodDaemonStatus, protocol.MethodSessionCreate}
			if got := s.recordedCalls(); !slices.Equal(got, wantCalls) {
				t.Fatalf("staging failure sent RPCs: %v", got)
			}
			contents, err := os.ReadFile(binary)
			if err != nil || string(contents) != "fake managed binary; never executed" {
				t.Fatalf("staging failure changed binary: %q, %v", contents, err)
			}
		})
	}
}
