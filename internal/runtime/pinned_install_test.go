package runtime

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
	"time"
)

func TestPinnedSemver(t *testing.T) {
	for _, tc := range []struct {
		a, b    string
		sign    int
		invalid bool
	}{
		{"v1.0.0-alpha", "1.0.0", -1, false},
		{"1.0.0-alpha.2", "1.0.0-alpha.10", -1, false},
		{"1.0.0-alpha.1", "1.0.0-alpha.beta", -1, false},
		{"1.0.0+one", "v1.0.0+two", 0, false},
		{"v999999999999999999999.0.0", "v2.0.0", 1, false},
		{"v01.0.0", "v1.0.0", 0, true},
		{"v1.0.0-01", "v1.0.0", 0, true},
		{"dev", "v1.0.0", 0, true},
	} {
		got, err := compareReleaseVersions(tc.a, tc.b)
		if (err != nil) != tc.invalid || !tc.invalid && got != tc.sign {
			t.Errorf("compare(%q,%q) = %d, %v", tc.a, tc.b, got, err)
		}
	}
}

func TestPinnedInstallNeverOverwrites(t *testing.T) {
	if assetName(goruntime.GOOS, goruntime.GOARCH) == "" {
		t.Skip("unsupported host")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := fakeRelease(t, []byte("new"), false)
	withFakeRelease(t, server)
	target := managedBinaryPath()
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("user file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := testInstaller().Install(context.Background()); err == nil {
		t.Fatal("overwrote existing target")
	}
	b, _ := os.ReadFile(target)
	if string(b) != "user file" {
		t.Fatalf("target = %q", b)
	}
}

func TestPinnedUpdateOnlyUpgrades(t *testing.T) {
	for _, tc := range []struct {
		name, version, wantErr string
	}{
		{"newer", "v999.0.0", "downgrade"},
		{"equal", testPairedReleaseTag, "already at the paired version"},
		{"equal with build metadata", testPairedReleaseTag + "+local", "already at the paired version"},
		{"unknown", "dev", "invalid semantic version"},
		{"older", "v0.1.0", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installer, target := fakePinnedUpdate(t, tc.version, false)
			old, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			var phase InstallPhase
			installer.OnProgress = func(p InstallProgress) { phase = p.Phase }
			var callbacks int
			err = installer.Update(t.Context(), func() error {
				callbacks++
				if phase != InstallUnpack {
					t.Fatalf("beforeReplace phase = %s, want unpack", phase)
				}
				files, err := filepath.Glob(filepath.Join(filepath.Dir(target), ".suna-install-*"))
				if err != nil || len(files) != 1 {
					t.Fatalf("no staged binary: %v, %v", files, err)
				}
				assertPinnedBinary(t, files[0], "new binary")
				assertPinnedBinary(t, target, string(old))
				return nil
			})
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || callbacks != 0 || phase != InstallDetecting {
					t.Fatalf("Update = %v, callbacks = %d, phase = %s", err, callbacks, phase)
				}
				assertPinnedBinary(t, target, string(old))
				return
			}
			if err != nil || callbacks != 1 || phase != InstallDone {
				t.Fatalf("Update = %v, callbacks = %d, phase = %s", err, callbacks, phase)
			}
			assertPinnedBinary(t, target, "new binary")
		})
	}
}

func fakePinnedUpdate(t *testing.T, version string, corruptChecksum bool) (*Installer, string) {
	t.Helper()
	if assetName(goruntime.GOOS, goruntime.GOARCH) == "" {
		t.Skip("unsupported App install platform")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	withFakeRelease(t, fakeRelease(t, []byte("new binary"), corruptChecksum))
	target := managedBinaryPath()
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte("old binary"), 0755); err != nil {
		t.Fatal(err)
	}
	installer := testInstaller()
	installer.readVersion = func(_ context.Context, path string) (string, error) {
		if path != target {
			t.Fatalf("unexpected version probe: %q", path)
		}
		return version, nil
	}
	return installer, target
}

func assertPinnedBinary(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil || string(b) != want {
		t.Fatalf("binary = %q, %v; want %q", b, err, want)
	}
}

func TestPinnedUpdateStagingFailureSkipsBeforeReplace(t *testing.T) {
	for _, tc := range []string{"download", "checksum", "late newer"} {
		t.Run(tc, func(t *testing.T) {
			installer, target := fakePinnedUpdate(t, "v0.1.0", tc == "checksum")
			old, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			var want string
			switch tc {
			case "download":
				server := httptest.NewServer(http.NotFoundHandler())
				t.Cleanup(server.Close)
				releaseBaseURL = server.URL
				want = "download runtime: HTTP 404"
			case "checksum":
				want = "checksum mismatch"
			case "late newer":
				installer.OnProgress = func(p InstallProgress) {
					if p.Phase == InstallUnpack {
						installer.readVersion = func(context.Context, string) (string, error) { return "v999.0.0", nil }
					}
				}
				want = "downgrade"
			}
			err = installer.Update(t.Context(), func() error {
				t.Fatal("beforeReplace called after failed staging")
				return nil
			})
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("Update = %v, want %q", err, want)
			}
			assertPinnedBinary(t, target, string(old))
		})
	}
}

func TestPinnedUpdateRechecksAfterBeforeReplace(t *testing.T) {
	busy := errors.New("runtime busy")
	for _, tc := range []struct {
		name, wantErr string
		want          error
	}{
		{name: "callback veto", want: busy},
		{name: "canceled", want: context.Canceled},
		{name: "user runtime appeared", wantErr: "user runtime detected"},
		{name: "target replaced", wantErr: "managed runtime changed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installer, target := fakePinnedUpdate(t, "v0.1.0", false)
			old, err := os.ReadFile(target)
			if err != nil {
				t.Fatal(err)
			}
			wantBinary := string(old)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			err = installer.Update(ctx, func() error {
				switch tc.name {
				case "callback veto":
					return busy
				case "canceled":
					cancel()
				case "user runtime appeared":
					external := filepath.Join(t.TempDir(), "external")
					if err := os.WriteFile(external, []byte("external"), 0755); err != nil {
						t.Fatal(err)
					}
					wellKnownPaths = func() []string { return []string{external} }
				case "target replaced":
					other := filepath.Join(filepath.Dir(target), "other")
					if err := os.WriteFile(other, old, 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.Rename(other, target); err != nil {
						t.Fatal(err)
					}
				}
				return nil
			})
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("Update = %v, want %v %s", err, tc.want, tc.wantErr)
			}
			assertPinnedBinary(t, target, wantBinary)
			if files, err := filepath.Glob(filepath.Join(filepath.Dir(target), ".suna-install-*")); err != nil || len(files) != 0 {
				t.Fatalf("staged binary not cleaned: %v, %v", files, err)
			}
		})
	}
}

func TestReadManagedVersionBoundsProbe(t *testing.T) {
	if goruntime.GOOS != "darwin" {
		t.Skip("shell fixture only on macOS")
	}
	t.Setenv("SUNA_RUN_DAEMON", "1")
	for _, tc := range []struct {
		name, script string
		want         error
		wantErr      string
	}{
		{name: "timeout", script: "exec /bin/sleep 10", want: context.DeadlineExceeded},
		{name: "oversized", script: "printf '%2048s' 'suna v0.1.0'", wantErr: "version output is too large"},
		{name: "unexpected output", script: "echo different-tool v0.1.0", wantErr: "unrecognized managed runtime version"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, target := fakePinnedUpdate(t, "v0.1.0", false)
			if err := os.WriteFile(target, []byte("#!/bin/sh\n[ \"$1\" = version ] || exit 1\n[ -z \"$SUNA_RUN_DAEMON\" ] || exit 1\n"+tc.script+"\n"), 0755); err != nil {
				t.Fatal(err)
			}
			ctx := t.Context()
			if tc.want == context.DeadlineExceeded {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 50*time.Millisecond)
				defer cancel()
			}
			version, err := ReadManagedVersion(ctx, target)
			if version != "" || err == nil || (tc.want != nil && !errors.Is(err, tc.want)) || (tc.wantErr != "" && !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("ReadManagedVersion = %q, %v; want %v %s", version, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestPinnedRecheckConcurrentInstall(t *testing.T) {
	if assetName(goruntime.GOOS, goruntime.GOARCH) == "" {
		t.Skip("unsupported host")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := fakeRelease(t, []byte("new"), false)
	withFakeRelease(t, server)
	target := managedBinaryPath()
	installer := testInstaller()
	installer.OnProgress = func(p InstallProgress) {
		if p.Phase == InstallUnpack {
			if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(target, []byte("concurrent"), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := installer.Install(context.Background()); err == nil {
		t.Fatal("concurrent runtime overwritten")
	}
	b, _ := os.ReadFile(target)
	if string(b) != "concurrent" {
		t.Fatalf("binary = %q", b)
	}
}

func TestUnsupportedAssets(t *testing.T) {
	for _, p := range [][2]string{{"darwin", "386"}, {"windows", "riscv64"}, {"linux", "arm64"}} {
		if got := assetName(p[0], p[1]); got != "" {
			t.Errorf("unexpected asset %s", got)
		}
	}
}

func TestPinnedRecheckUserRuntime(t *testing.T) {
	if assetName(goruntime.GOOS, goruntime.GOARCH) == "" {
		t.Skip("unsupported host")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	server := fakeRelease(t, []byte("new"), false)
	withFakeRelease(t, server)
	installer := testInstaller()
	installer.OnProgress = func(p InstallProgress) {
		if p.Phase == InstallUnpack {
			wellKnownPaths = func() []string { return []string{filepath.Join(home, "user-suna")} }
			if err := os.WriteFile(filepath.Join(home, "user-suna"), []byte("user"), 0755); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := installer.Install(context.Background()); err == nil {
		t.Fatal("user runtime appeared during download")
	}
	if _, err := os.Lstat(managedBinaryPath()); !os.IsNotExist(err) {
		t.Fatalf("unexpected target: %v", err)
	}
}
