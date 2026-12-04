package runtime

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// releaseInfoServer 提供 appReleaseBaseURL 的测试替身。
func releaseInfoServer(t *testing.T, body string, status int) *http.Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		if !strings.HasSuffix(r.URL.Path, "/"+releaseInfoName) {
			t.Errorf("unexpected path %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	old := appReleaseBaseURL
	appReleaseBaseURL = server.URL
	t.Cleanup(func() { appReleaseBaseURL = old })
	return server.Client()
}

func TestFetchReleaseInfo(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		version    string
		want       string
		valid      bool
	}{
		{"stable", `{"version":"1.2.3","runtime_version":"v4.5.6"}`, http.StatusOK, "1.2.3", "v4.5.6", true},
		{"v prefix on request", `{"version":"1.2.3","runtime_version":"v4.5.6"}`, http.StatusOK, "v1.2.3", "v4.5.6", true},
		{"version mismatch", `{"version":"1.2.4","runtime_version":"v4.5.6"}`, http.StatusOK, "1.2.3", "", false},
		{"unstable runtime", `{"version":"1.2.3","runtime_version":"v4.5.6-rc.1"}`, http.StatusOK, "1.2.3", "", false},
		{"missing runtime", `{"version":"1.2.3"}`, http.StatusOK, "1.2.3", "", false},
		{"not json", `nope`, http.StatusOK, "1.2.3", "", false},
		{"http error", ``, http.StatusNotFound, "1.2.3", "", false},
		{"empty version", `{"version":"1.2.3","runtime_version":"v4.5.6"}`, http.StatusOK, "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := releaseInfoServer(t, tc.body, tc.status)
			info, err := fetchReleaseInfo(context.Background(), client, tc.version)
			if (err == nil) != tc.valid {
				t.Fatalf("err = %v", err)
			}
			if tc.valid && info.RuntimeVersion != tc.want {
				t.Fatalf("runtime = %q, want %q", info.RuntimeVersion, tc.want)
			}
		})
	}
}

func TestFetchReleaseInfoRejectsOversizedBody(t *testing.T) {
	client := releaseInfoServer(t, strings.Repeat(" ", releaseInfoLimit+1), http.StatusOK)
	if _, err := fetchReleaseInfo(context.Background(), client, "1.2.3"); err == nil {
		t.Fatal("accepted oversized release info")
	}
}

// 网络失败时 FetchPairedTag 返回空串，调用方保留现状而不猜版本。
func TestFetchPairedTagReturnsEmptyOnFailure(t *testing.T) {
	old := appReleaseBaseURL
	appReleaseBaseURL = "https://127.0.0.1:1"
	t.Cleanup(func() { appReleaseBaseURL = old })
	if tag := FetchPairedTag(context.Background(), "1.2.3"); tag != "" {
		t.Fatalf("tag = %q, want empty", tag)
	}
}

// 非稳定版本读不到元信息，不能猜。
func TestFetchPairedTagRejectsDevVersion(t *testing.T) {
	if tag := FetchPairedTag(context.Background(), "dev"); tag != "" {
		t.Fatalf("tag = %q, want empty", tag)
	}
}
