package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakeAppUpdateSource struct {
	manifest string
	reads    int
	closes   int
	opened   string
}

func (s *fakeAppUpdateSource) Manifest(context.Context, bool) (io.ReadCloser, error) {
	s.reads++
	return &countedAppManifest{Reader: strings.NewReader(s.manifest), closes: &s.closes}, nil
}

func (s *fakeAppUpdateSource) Open(_ context.Context, url string) (io.ReadCloser, error) {
	s.opened = url
	return io.NopCloser(strings.NewReader("archive")), nil
}

type countedAppManifest struct {
	io.Reader
	closes *int
}

func (b *countedAppManifest) Close() error {
	*b.closes++
	return nil
}

func TestAppUpdateFeedMetadata(t *testing.T) {
	const fields = `"notes":"runtime_version: v99.0.0", "url":"https://example.com/app", "signature":"test-signature"`
	const valid = `{"version":"2.0.0", "runtime_version":"v1.9.0", ` + fields + `}`
	match := &mygo.Update{Version: "2.0.0"}
	for _, tc := range []struct {
		name, manifest string
		offer          *mygo.Update
		checkErr       error
		wantHint       string
	}{
		{name: "stable and bound", manifest: valid, offer: match, wantHint: "v1.9.0"},
		{name: "different offer", manifest: valid, offer: &mygo.Update{Version: "3.0.0"}},
		{name: "prerelease App offer", manifest: `{"version":"2.0.0-beta.1", "runtime_version":"v1.9.0", ` + fields + `}`, offer: &mygo.Update{Version: "2.0.0-beta.1"}},
		{name: "missing CI field ignores notes", manifest: `{"version":"2.0.0", ` + fields + `}`, offer: match},
		{name: "bad type", manifest: `{"version":"2.0.0", "runtime_version":42, ` + fields + `}`, offer: match},
		{name: "not a tag", manifest: `{"version":"2.0.0", "runtime_version":"1.9.0", ` + fields + `}`, offer: match},
		{name: "incomplete version", manifest: `{"version":"2.0.0", "runtime_version":"v1.9", ` + fields + `}`, offer: match},
		{name: "leading zero", manifest: `{"version":"2.0.0", "runtime_version":"v1.09.0", ` + fields + `}`, offer: match},
		{name: "prerelease", manifest: `{"version":"2.0.0", "runtime_version":"v1.9.0-beta.1", ` + fields + `}`, offer: match},
		{name: "build metadata", manifest: `{"version":"2.0.0", "runtime_version":"v1.9.0+build", ` + fields + `}`, offer: match},
		{name: "duplicate CI field", manifest: `{"version":"2.0.0", "runtime_version":"v1.9.0", "runtime_version":"v2.0.0", ` + fields + `}`, offer: match},
		{name: "up to date", manifest: valid},
		{name: "check failed after reading", manifest: valid, offer: match, checkErr: errors.New("fake MyGo error")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := &fakeAppUpdateSource{manifest: tc.manifest}
			u, hint, err := checkAppUpdate(t.Context(), fake, func(ctx context.Context, src mygo.UpdateSource) (*mygo.Update, error) {
				body, err := src.Manifest(ctx, false)
				if err != nil {
					t.Fatal(err)
				}
				defer body.Close()
				if data, err := io.ReadAll(body); err != nil || string(data) != tc.manifest {
					t.Fatalf("MyGo did not receive the original manifest: %s (%v)", data, err)
				}
				return tc.offer, tc.checkErr
			})
			want := tc.offer
			if tc.checkErr != nil {
				want = nil
			}
			if u != want || hint != tc.wantHint || err != tc.checkErr {
				t.Fatalf("check = (%v, %q, %v), want (%v, %q, %v)", u, hint, err, want, tc.wantHint, tc.checkErr)
			}
			if fake.reads != 1 || fake.closes != 1 || fake.opened != "" {
				t.Fatalf("unexpected source calls: reads %d, closes %d, archive %q", fake.reads, fake.closes, fake.opened)
			}
		})
	}
}

func TestAppUpdateFeedLimitsAndPreservesOpen(t *testing.T) {
	fake := &fakeAppUpdateSource{manifest: strings.Repeat(" ", appManifestLimit+1)}
	src := &appManifestSource{UpdateSource: fake}
	if body, err := src.Manifest(t.Context(), false); err == nil {
		_ = body.Close()
		t.Fatal("accepted oversized manifest")
	}
	if fake.reads != 1 || fake.closes != 1 {
		t.Fatalf("source calls: reads %d, closes %d", fake.reads, fake.closes)
	}
	const url = "https://example.com/update.tar.gz"
	body, err := src.Open(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if got, err := io.ReadAll(body); string(got) != "archive" || fake.opened != url || err != nil {
		t.Fatalf("unexpected archive response %q from %q: %v", got, fake.opened, err)
	}
}

func TestAppUpdateBannerCompanionHint(t *testing.T) {
	const tag = "v1.9.0"
	needsCompanion := true
	u := &Updater{
		updateSnapshot: updateSnapshot{state: UpdateAvailable, version: "2.0.0", runtimeHint: tag},
		runtimeNeedsCompanion: func(got string) bool {
			if got != tag {
				t.Fatalf("unexpected companion hint tag: %q", got)
			}
			return needsCompanion
		},
	}
	installs := 0
	tester := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, func() { installs++ }) }, 480, 140)
	for _, lang := range []string{"en", "zh-Hans"} {
		tester.SetLocale(lang)
		msg := locales.In(lang)
		hint := msg.AppUpdateRuntimeCompanion(tag)
		needsCompanion = true
		tester.Frame()
		if !tester.HasText(hint) || !tester.HasText(msg.ActionInstallRestart()) || tester.HasText(msg.ActionUpdateRuntime()) {
			t.Fatalf("missing hint or unexpected actions: %q", tester.Texts())
		}
		needsCompanion = false // Runtime can change while this offer is visible.
		tester.Frame()
		if tester.HasText(hint) || !tester.HasText(msg.ActionInstallRestart()) {
			t.Fatalf("stale companion hint or missing App update action: %q", tester.Texts())
		}
		if err := tester.Click(msg.ActionInstallRestart()); err != nil {
			t.Fatal(err)
		}
	}
	if installs != 2 {
		t.Fatalf("App update action invoked %d times", installs)
	}
}
