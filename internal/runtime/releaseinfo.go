package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/egoist/mygo/netproxy"
)

// appReleaseBaseURL 是 App 自己发布页的下载基地址，与 Runtime 的 releaseBaseURL 不同。
// 测试用本地服务器替换。
var appReleaseBaseURL = "https://github.com/alanchenchen/suna-app/releases/download"

// releaseInfoName 是与安装包并列发布的 App 自有元信息。
//
// 不写进 MyGo 的更新清单：清单由框架生成和校验，App 只在需要时单独读这一份。
const releaseInfoName = "suna-app-info.json"

// releaseInfoLimit 是一次读取的上限；这份文件只放少量字段。
const releaseInfoLimit = 64 << 10

// ReleaseInfo 是 App 自己的发版元信息，与同一 tag 的安装包一起发布。
//
// 它不签名，也不授权任何安装动作：只说明这个 App 版本验收过哪个 Runtime。
// 真正的校验在下载归档后的 SHA256 与 Ed25519 上。
type ReleaseInfo struct {
	Version        string `json:"version"`
	RuntimeVersion string `json:"runtime_version"`
}

// FetchReleaseInfo 读取 appVersion 对应 release 里的元信息。
func FetchReleaseInfo(ctx context.Context, appVersion string) (ReleaseInfo, error) {
	return fetchReleaseInfo(ctx, &http.Client{Transport: netproxy.Transport()}, appVersion)
}

func fetchReleaseInfo(ctx context.Context, client *http.Client, appVersion string) (ReleaseInfo, error) {
	var info ReleaseInfo
	appVersion = strings.TrimPrefix(strings.TrimSpace(appVersion), "v")
	if appVersion == "" {
		return info, errors.New("cannot resolve the App version for release info")
	}
	raw := strings.TrimRight(appReleaseBaseURL, "/") + "/v" + url.PathEscape(appVersion) + "/" + releaseInfoName
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return info, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return info, fmt.Errorf("read release info: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return info, fmt.Errorf("read release info: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, releaseInfoLimit+1))
	if err != nil {
		return info, err
	}
	if len(data) > releaseInfoLimit {
		return info, errors.New("release info is too large")
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("read release info: %w", err)
	}
	// 版本必须与请求的一致：CDN 缓存或竞态都可能给出别的版本。
	if strings.TrimPrefix(strings.TrimSpace(info.Version), "v") != appVersion {
		return ReleaseInfo{}, fmt.Errorf("release info is for version %q, want %q", info.Version, appVersion)
	}
	if !StableReleaseTag(info.RuntimeVersion) {
		return ReleaseInfo{}, fmt.Errorf("release info holds no stable Runtime version")
	}
	return info, nil
}
