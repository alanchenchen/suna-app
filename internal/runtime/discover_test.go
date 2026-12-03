package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// withFakeDiscovery 替换发现链路的注入点，测试结束后恢复。
func withFakeDiscovery(t *testing.T, pathBinary, home string, wellKnown []string) {
	t.Helper()
	origLookPath := lookPath
	origHome := userHomeDir
	origWellKnown := wellKnownPaths
	t.Cleanup(func() {
		lookPath = origLookPath
		userHomeDir = origHome
		wellKnownPaths = origWellKnown
	})

	lookPath = func(name string) (string, error) {
		if pathBinary == "" {
			return "", os.ErrNotExist
		}
		return pathBinary, nil
	}
	userHomeDir = func() (string, error) { return home, nil }
	wellKnownPaths = func() []string { return wellKnown }
}

// 发现优先级：PATH 优先于常见位置，常见位置优先于托管目录。
func TestDiscoverPriority(t *testing.T) {
	home := t.TempDir()
	managed := filepath.Join(home, ".suna", "suna")
	if runtime.GOOS == "windows" {
		managed += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("path wins", func(t *testing.T) {
		withFakeDiscovery(t, "/usr/local/bin/suna", home, nil)
		if got := Discover(); got != "/usr/local/bin/suna" {
			t.Fatalf("Discover() = %q, want PATH binary", got)
		}
	})

	t.Run("well known before managed", func(t *testing.T) {
		wellKnown := filepath.Join(home, "custom", "suna")
		if err := os.MkdirAll(filepath.Dir(wellKnown), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wellKnown, []byte("x"), 0o755); err != nil {
			t.Fatal(err)
		}
		withFakeDiscovery(t, "", home, []string{wellKnown})
		if got := Discover(); got != wellKnown {
			t.Fatalf("Discover() = %q, want well-known binary", got)
		}
	})

	t.Run("managed fallback", func(t *testing.T) {
		withFakeDiscovery(t, "", home, nil)
		if got := Discover(); got != managed {
			t.Fatalf("Discover() = %q, want managed binary %q", got, managed)
		}
	})

	t.Run("nothing installed", func(t *testing.T) {
		empty := t.TempDir()
		withFakeDiscovery(t, "", empty, nil)
		if got := Discover(); got != "" {
			t.Fatalf("Discover() = %q, want empty", got)
		}
	})
}

// 归属判断：PATH 与常见位置算用户自己装的，托管目录算 App 装的。
func TestOwnershipDetection(t *testing.T) {
	home := t.TempDir()
	managed := filepath.Join(home, ".suna", "suna")
	if runtime.GOOS == "windows" {
		managed += ".exe"
	}
	if err := os.MkdirAll(filepath.Dir(managed), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managed, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}

	t.Run("user runtime", func(t *testing.T) {
		withFakeDiscovery(t, "/opt/homebrew/bin/suna", home, nil)
		if got, _ := Detect(); got != OwnershipUser {
			t.Fatalf("Detect() = %v, want user", got)
		}
	})

	t.Run("app runtime", func(t *testing.T) {
		withFakeDiscovery(t, "", home, nil)
		if got, _ := Detect(); got != OwnershipApp {
			t.Fatalf("Detect() = %v, want app", got)
		}
	})

	t.Run("none", func(t *testing.T) {
		withFakeDiscovery(t, "", t.TempDir(), nil)
		if got, _ := Detect(); got != OwnershipNone {
			t.Fatalf("Detect() = %v, want none", got)
		}
	})
}

const serveHelperEndpoint = "SUNA_APP_TEST_SERVE_ENDPOINT"

// 测试二进制充当假 serve，避免依赖 Unix shell 或安装真实 Runtime。
func TestMain(m *testing.M) {
	if endpoint := os.Getenv(serveHelperEndpoint); endpoint != "" {
		if len(os.Args) != 3 || os.Args[1] != "serve" || os.Args[2] != "--json" {
			fmt.Fprintln(os.Stderr, "expected serve --json")
			os.Exit(2)
		}
		if _, ok := os.LookupEnv("SUNA_RUN_DAEMON"); ok {
			fmt.Fprintln(os.Stderr, "unexpected daemon mode")
			os.Exit(2)
		}
		fmt.Printf("{\"status\":\"ready\",\"pid\":1,\"tcp_endpoint\":%q}\n", endpoint)
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func TestLaunchServeOutput(t *testing.T) {
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name     string
		endpoint string
		ok       bool
	}{
		{"loopback", "127.0.0.1:12345", true},
		{"non-loopback", "0.0.0.0:12345", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(serveHelperEndpoint, tt.endpoint)
			t.Setenv("SUNA_RUN_DAEMON", "1")
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			t.Setenv("GORACE", "atexit_sleep_ms=0")
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			result, err := Launch(ctx, binary)
			if !tt.ok {
				if !errors.Is(err, &Error{Kind: ErrIncompatible}) {
					t.Fatalf("Launch() error = %v, want non-loopback rejection", err)
				}
				return
			}
			if err != nil || result != (ServeResult{Status: "ready", PID: 1, TCPEndpoint: tt.endpoint}) {
				t.Fatalf("Launch() = %+v, %v", result, err)
			}
		})
	}
}
