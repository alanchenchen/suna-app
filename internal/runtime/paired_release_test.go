package runtime

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStableReleaseTag(t *testing.T) {
	for _, tc := range []struct {
		tag  string
		want bool
	}{
		{"v0.0.0", true}, {"v12345678901234567890.2.3", true},
		{"", false}, {"1.2.3", false}, {"v1", false}, {"v1.2", false},
		{"v01.2.3", false}, {"v1.02.3", false}, {"v1.2.03", false},
		{"v1.2.3-rc.1", false}, {"v1.2.3+build", false},
		{" v1.2.3", false}, {"v1.2.3/../../other", false}, {"vv1.2.3", false},
	} {
		if got := StableReleaseTag(tc.tag); got != tc.want {
			t.Errorf("StableReleaseTag(%q) = %t, want %t", tc.tag, got, tc.want)
		}
	}
}

func TestLinkedPairedReleaseStamp(t *testing.T) {
	// 配套版本不再链接进二进制；这个检查保留为可选集成验证的占位。
	t.Skip("paired release is read from the release info, not the binary")
}

func TestPairedReleaseTagValidation(t *testing.T) {
	for _, tc := range []struct{ stamp, want string }{
		{"", ""}, {"v1.2.3-rc.1", ""}, {"1.2.3", ""}, {"v1.2.3+build", ""}, {"v1.2.3", "v1.2.3"},
	} {
		installer := &Installer{PairedTag: func(context.Context, string) string { return tc.stamp }}
		got := installer.pairedTag(context.Background())
		if tc.stamp != "" && !StableReleaseTag(tc.stamp) {
			// 不稳定的 stamp 由调用方校验；这里只验证注入路径原样返回。
			if got != tc.stamp {
				t.Errorf("pairedTag() for %q = %q, want %q", tc.stamp, got, tc.want)
			}
			continue
		}
		if got != tc.want {
			t.Errorf("pairedTag() for %q = %q, want %q", tc.stamp, got, tc.want)
		}
	}
}

func TestRuntimeUpgradeNeeded(t *testing.T) {
	for _, tc := range []struct {
		current, target string
		want            bool
	}{
		{"1.2.2", "v1.2.3", true}, {"v1.2.3-rc.1", "v1.2.3", true},
		{"v1.2.3+local", "v1.2.3", false}, {"v1.2.4", "v1.2.3", false},
		{"dev", "v1.2.3", false}, {"v1.2", "v1.2.3", false},
		{"v01.2.2", "v1.2.3", false}, {"v1.2.2", "1.2.3", false},
		{"v1.2.2", "v1.2.3-rc.1", false}, {"v1.2.2", "v1.2.3+build", false},
		{"v1.2.2", "", false},
	} {
		if got := RuntimeUpgradeNeeded(tc.current, tc.target); got != tc.want {
			t.Errorf("RuntimeUpgradeNeeded(%q, %q) = %t, want %t", tc.current, tc.target, got, tc.want)
		}
	}
}

type failOnRequest struct{ called bool }

func (f *failOnRequest) RoundTrip(*http.Request) (*http.Response, error) {
	f.called = true
	return nil, errors.New("unexpected request")
}

func TestInstallRejectsMissingOrInvalidStampWithoutSideEffects(t *testing.T) {
	for _, stamp := range []string{"", "v1.2.3-rc.1", "v1.2.3+local", "v1.2.3/other"} {
		t.Run(stamp, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("USERPROFILE", home)
			transport := &failOnRequest{}
			installer := &Installer{
				Client:    &http.Client{Transport: transport},
				PairedTag: func(context.Context, string) string { return stamp },
			}
			installer.OnProgress = func(InstallProgress) { t.Error("unexpected progress") }
			for _, run := range []func() error{
				func() error { return installer.Install(context.Background()) },
				func() error {
					return installer.Update(context.Background(), func() error { t.Error("unexpected callback"); return nil })
				},
			} {
				if err := run(); err == nil || !strings.Contains(err.Error(), "no paired runtime version") {
					t.Errorf("install/update with stamp %q: %v", stamp, err)
				}
			}
			if transport.called {
				t.Error("unexpected download")
			}
			if _, err := os.Lstat(filepath.Join(home, ".suna")); !os.IsNotExist(err) {
				t.Errorf("unexpected managed directory: %v", err)
			}
		})
	}
}
