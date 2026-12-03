package ui

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/netproxy"
	"golang.org/x/mod/semver"
)

// MyGo 没有公开默认 feed 的 URL 或 UpdateSource。这里与 mygo.json 的
// updates.github 保持一致，使用 MyGo 默认的 GitHub 每平台稳定发布路径。
const appUpdateFeed = "https://github.com/alanchenchen/suna-app/releases/latest/download/"
const appManifestLimit = 1 << 20 // MyGo UpdateSource 的清单大小上限。

var appUpdateHTTP = &http.Client{
	Transport: netproxy.Transport(),
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return errors.New("too many update redirects")
		}
		return checkAppUpdateURL(req)
	},
}

type githubAppUpdateSource struct{}

func (s githubAppUpdateSource) Manifest(ctx context.Context, _ bool) (io.ReadCloser, error) {
	return s.Open(ctx, appUpdateFeed+"update-"+runtime.GOOS+"-"+runtime.GOARCH+".json")
}

func (githubAppUpdateSource) Open(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	if err := checkAppUpdateURL(req); err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "mygo-updater")
	resp, err := appUpdateHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("update download: %s", resp.Status)
	}
	return resp.Body, nil
}

func checkAppUpdateURL(req *http.Request) error {
	if req.URL.Scheme != "https" || req.URL.Host == "" || req.URL.User != nil {
		return errors.New("update download requires HTTPS without credentials")
	}
	return nil
}

type appManifestMetadata struct {
	Version        string `json:"version"`
	RuntimeVersion string `json:"runtime_version"`
}

// appManifestSource 只为一次检查捕获提示字段，将同一份清单原样交给 MyGo。
// 后续下载仍经过 Open，由 MyGo 验证签名并安装 App。
type appManifestSource struct {
	mygo.UpdateSource
	metadata appManifestMetadata
}

func (s *appManifestSource) Manifest(ctx context.Context, prereleases bool) (io.ReadCloser, error) {
	s.metadata = appManifestMetadata{}
	body, err := s.UpdateSource.Manifest(ctx, prereleases)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, appManifestLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > appManifestLimit {
		return nil, errors.New("App update manifest is too large")
	}
	var metadata appManifestMetadata
	if json.Unmarshal(data, &metadata) == nil {
		s.metadata = metadata
	}
	return io.NopCloser(bytes.NewReader(data)), nil
}

func stableUpdateTag(tag string) bool {
	return semver.IsValid(tag) && semver.Canonical(tag) == tag && semver.Prerelease(tag) == ""
}

func (s *appManifestSource) runtimeHint(update *mygo.Update) string {
	m := s.metadata
	if update != nil && m.Version == update.Version && stableUpdateTag("v"+update.Version) && stableUpdateTag(m.RuntimeVersion) {
		return m.RuntimeVersion
	}
	return ""
}

func checkAppUpdate(ctx context.Context, source mygo.UpdateSource, check func(context.Context, mygo.UpdateSource) (*mygo.Update, error)) (*mygo.Update, string, error) {
	src := &appManifestSource{UpdateSource: source}
	update, err := check(ctx, src)
	if err != nil {
		return nil, "", err
	}
	return update, src.runtimeHint(update), nil
}

// SetSource 是进程级 API；这个 App 的所有 MyGo 检查都从这里串行通过。
// Check 返回的 offer 自带来源，恢复默认值不会影响该 offer 的安装。
var appUpdateCheckMu sync.Mutex

func checkMyGoWithSource(ctx context.Context, src mygo.UpdateSource) (*mygo.Update, error) {
	appUpdateCheckMu.Lock()
	defer appUpdateCheckMu.Unlock()
	mygo.Updater.SetSource(src)
	defer mygo.Updater.SetSource(nil)
	return mygo.Updater.Check(ctx)
}
