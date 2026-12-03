package app

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

func TestRuntimeUpdateFollowsAppUpgrade(t *testing.T) {
	for _, name := range []string{"ordinary startup", "idle", "other client", "active session", "download failure", "incompatible", "unverified daemon", "user installation", "same version", "newer version", "newer running daemon"} {
		t.Run(name, func(t *testing.T) {
			server := newUpdateTestServer(t)
			server.sessions = protocol.SessionListResult{Sessions: []protocol.SessionInfo{{ID: "selected", Status: protocol.SessionStatusIdle, LastAttachedAt: "2026-01-01T00:00:00Z"}}}
			proc := &updateTestProcess{}
			proc.wait = func(ctx context.Context) error {
				select {
				case <-server.disconnects:
					proc.exited.Store(true)
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			a, _ := fakeManagedUpdateApp(t, server, proc, updateTestPID)
			status := server.status.(protocol.DaemonStatusResult)
			switch name {
			case "other client":
				status.Connections = 2
			case "active session":
				server.sessions = protocol.SessionListResult{Sessions: []protocol.SessionInfo{{ID: "selected", Status: protocol.SessionStatusRunning}}}
			case "incompatible":
				server.methods = nil
			case "newer running daemon":
				server.version = "v999.0.0"
			case "unverified daemon":
				proc.wrongImage.Store(true)
			case "user installation":
				a.discoverRuntime = func() string { return filepath.Join(t.TempDir(), "external-suna") }
				a.launchRuntime = func(context.Context, string) (runtime.ServeResult, error) {
					return runtime.ServeResult{PID: updateTestPID, TCPEndpoint: server.endpoint}, nil
				}
			case "same version", "newer version":
				if name == "same version" {
					server.version = testPairedRuntimeTag
				} else {
					server.version = "v999.0.0"
				}
				v := server.version
				a.readRuntimeVersion = func(context.Context, string) (string, error) { return v, nil }
			}
			server.status = status
			wantUpgrade := name == "idle"
			staged := 0
			a.installUpdate = func(_ context.Context, _ func(runtime.InstallProgress), beforeReplace func() error) error {
				staged++
				if !a.Starting() {
					t.Fatal("started update after startup finished")
				}
				if name == "download failure" {
					return errors.New("offline")
				}
				if !wantUpgrade {
					t.Fatal("unsafe startup update reached the installer")
				}
				if err := beforeReplace(); err != nil {
					return err
				}
				a.readRuntimeVersion = func(context.Context, string) (string, error) { return testPairedRuntimeTag, nil }
				server.mu.Lock()
				server.version = testPairedRuntimeTag
				server.methods = append(slices.Clone(protocol.RequiredMethods), protocol.MethodDaemonStatus)
				server.mu.Unlock()
				return nil
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
			defer cancel()
			a.Start(ctx, name != "ordinary startup")
			wantStatus, wantSession := StatusReady, "selected"
			switch name {
			case "active session":
				wantSession = "" // 启动恢复不接管其他客户端正在运行的会话。
			case "incompatible":
				wantStatus, wantSession = StatusIncompatible, ""
			}
			if a.Starting() || a.Status() != wantStatus || a.RuntimeUpdate().Phase != "" || a.CurrentSessionID() != wantSession {
				t.Fatalf("startup ended at %v, session %q, update %+v", a.Status(), a.CurrentSessionID(), a.RuntimeUpdate())
			}
			want := 0
			if wantUpgrade || name == "download failure" {
				want = 1
			}
			if staged != want {
				t.Fatalf("installer calls = %d, want %d", staged, want)
			}
			hello := a.Hello()
			if proc.exited.Load() != wantUpgrade || (hello != nil && hello.RuntimeVersion == testPairedRuntimeTag) != (wantUpgrade || name == "same version") {
				t.Fatalf("unexpected exit/version: %v / %+v", proc.exited.Load(), hello)
			}
			for _, method := range server.recordedCalls() {
				if method == protocol.MethodSessionCreate || method == protocol.MethodAgentCancel {
					t.Fatalf("startup sent %s", method)
				}
			}
		})
	}
}
