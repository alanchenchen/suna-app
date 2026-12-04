package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/version"
	"github.com/egoist/mygo/netproxy"
)

// releaseBaseURL is the official release download base; tests use a local server.
var releaseBaseURL = "https://github.com/alanchenchen/suna/releases/download"

// installTimeout 是下载与安装的总超时。
const installTimeout = 10 * time.Minute

// InstallPhase 是引导安装的阶段，供 UI 渲染进度。
type InstallPhase string

const (
	InstallDetecting InstallPhase = "detecting"
	InstallDownload  InstallPhase = "download"
	InstallVerify    InstallPhase = "verify"
	InstallUnpack    InstallPhase = "unpack"
	InstallDone      InstallPhase = "done"
)

// InstallProgress 是安装进度快照。
type InstallProgress struct {
	Phase      InstallPhase
	Downloaded int64
	Total      int64
}

// Installer installs the Runtime at ~/.suna/suna (suna.exe on Windows).
type Installer struct {
	// Client 用于下载；默认带超时的 http.Client。
	Client *http.Client
	// OnProgress 在进度变化时回调；必须快速返回。
	OnProgress func(InstallProgress)
	// AppVersion 是当前 App 版本，用来读自己 release 的元信息。
	AppVersion string
	// PairedTag 可替换配套版本的来源；nil 时读 release 元信息。
	PairedTag func(context.Context, string) string
	// 测试安装流程时可替换版本探测，不依赖启动 shell 或系统首次执行延迟。
	readVersion func(context.Context, string) (string, error)
}

// NewInstaller 创建安装器。
//
// 下载走 netproxy：系统代理与 VPN 必须覆盖 Runtime 下载，否则 App 能更新
// 而 Runtime 装不上。
func NewInstaller() *Installer {
	return &Installer{
		Client:     &http.Client{Timeout: installTimeout, Transport: netproxy.Transport()},
		AppVersion: version.Current(),
	}
}

func (i *Installer) progress(p InstallProgress) {
	if i.OnProgress != nil {
		i.OnProgress(p)
	}
}

// pairedTag 返回本 App 版本验收过的 Runtime 版本。
func (i *Installer) pairedTag(ctx context.Context) string {
	if i.PairedTag != nil {
		return i.PairedTag(ctx, i.AppVersion)
	}
	return FetchPairedTag(ctx, i.AppVersion)
}

// Install downloads and verifies the pinned release, then installs only if no
// Runtime is detected and the target does not already exist.
func (i *Installer) Install(ctx context.Context) error {
	return i.installPinned(ctx, false)
}

func assetName(goos, goarch string) string {
	if goarch != "amd64" && goarch != "arm64" {
		return ""
	}
	switch goos {
	case "darwin":
		return "suna-darwin-" + goarch + ".zip"
	case "windows":
		return "suna-windows-" + goarch + ".zip"
	}
	return ""
}

// download downloads the archive to a temporary file.
func (i *Installer) download(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	resp, err := i.Client.Do(req)
	if err != nil {
		return "", fmt.Errorf("download runtime: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download runtime: HTTP %d", resp.StatusCode)
	}

	const maxArchiveSize = 256 << 20
	if resp.ContentLength > maxArchiveSize {
		return "", fmt.Errorf("runtime archive too large")
	}
	total := max(0, resp.ContentLength)
	file, err := os.CreateTemp("", "suna-runtime-*.zip")
	if err != nil {
		return "", err
	}
	path := file.Name()
	keep := false
	defer func() {
		_ = file.Close()
		if !keep {
			_ = os.Remove(path)
		}
	}()

	buf := make([]byte, 256<<10)
	var written int64
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > maxArchiveSize {
				return "", fmt.Errorf("runtime archive too large")
			}
			if _, err := file.Write(buf[:n]); err != nil {
				return "", err
			}
			i.progress(InstallProgress{Phase: InstallDownload, Downloaded: written, Total: total})
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}
	if err := file.Close(); err != nil {
		return "", err
	}
	keep = true
	return path, nil
}

// verifyChecksum 用 checksums.txt 校验 archive 的 SHA256。
func verifyChecksum(ctx context.Context, client *http.Client, url, name, archive string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("download checksums: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download checksums: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}

	want := ""
	for _, line := range strings.Split(string(body), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && strings.TrimPrefix(fields[1], "*") == name {
			want = strings.ToLower(fields[0])
			break
		}
	}
	if want == "" {
		return fmt.Errorf("checksums.txt has no entry for %s", name)
	}

	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return err
	}
	if got := hex.EncodeToString(hash.Sum(nil)); got != want {
		return fmt.Errorf("checksum mismatch for %s", name)
	}
	return nil
}
