package runtime

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const testPairedReleaseTag = "v0.32.3"

// testPairedTag 是测试用的配套版本来源，不访问网络。
func testPairedTag(context.Context, string) string { return testPairedReleaseTag }

// testInstaller 构造一个不访问 release 元信息的安装器。
func testInstaller() *Installer {
	return &Installer{Client: http.DefaultClient, PairedTag: testPairedTag}
}

// useTestPairedRelease 保留调用点语义：配套版本由 testInstaller 注入。
func useTestPairedRelease(*testing.T) {}

// fakeRelease 启动一个假的 GitHub Releases API，返回 asset 与 checksums。
//
// 覆盖安装器的完整链路：查询 release → 选 asset → 下载 →
// 校验 SHA256 → 解压 → 写入托管路径。
func fakeRelease(t *testing.T, binaryContent []byte, corruptChecksum bool) *httptest.Server {
	t.Helper()
	useTestPairedRelease(t)

	asset := assetName(runtime.GOOS, runtime.GOARCH)
	if asset == "" {
		t.Skip("unsupported App install platform")
	}
	archive := zipWithBinary(t, binaryContent)

	sum := sha256.Sum256(archive)
	digest := hex.EncodeToString(sum[:])
	if corruptChecksum {
		digest = "0000000000000000000000000000000000000000000000000000000000000000"
	}
	checksums := fmt.Sprintf("%s  %s\n", digest, asset)

	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	mux.HandleFunc("/releases/"+testPairedReleaseTag+"/metadata", func(w http.ResponseWriter, r *http.Request) {
		payload := map[string]any{
			"tag_name": "v9.9.9",
			"assets": []map[string]any{
				{"name": asset, "browser_download_url": server.URL + "/" + asset, "size": len(archive)},
				{"name": "checksums.txt", "browser_download_url": server.URL + "/checksums.txt", "size": len(checksums)},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(payload)
	})
	mux.HandleFunc("/releases/"+testPairedReleaseTag+"/"+asset, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(archive)
	})
	mux.HandleFunc("/releases/"+testPairedReleaseTag+"/checksums.txt", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(checksums))
	})

	return server
}

// zipWithBinary 构造一个只含 suna 可执行文件的 zip。
func zipWithBinary(t *testing.T, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	name := "suna"
	if runtime.GOOS == "windows" {
		name = "suna.exe"
	}
	file, err := writer.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withFakeRelease 把安装器的发布地址指向假服务器。
func withFakeRelease(t *testing.T, server *httptest.Server) {
	t.Helper()
	useTestPairedRelease(t)
	oldLookPath, oldWellKnown, oldHome := lookPath, wellKnownPaths, userHomeDir
	// 先把调用方已确定的 home 导出到环境变量，再交回 os.UserHomeDir：
	// Windows 读 USERPROFILE，Unix 读 HOME。这样 withStubs 设的临时目录
	// 和只用 Setenv 的测试都能得到同一个 home。
	if home, err := userHomeDir(); err == nil && home != "" {
		t.Setenv("HOME", home)
		t.Setenv("USERPROFILE", home)
	}
	userHomeDir = os.UserHomeDir
	lookPath = func(string) (string, error) { return "", fmt.Errorf("not found") }
	wellKnownPaths = func() []string { return nil }
	t.Cleanup(func() { lookPath, wellKnownPaths, userHomeDir = oldLookPath, oldWellKnown, oldHome })
	original := releaseBaseURL
	releaseBaseURL = server.URL + "/releases"
	t.Cleanup(func() { releaseBaseURL = original })
}

// 完整安装链路：查询 → 下载 → 校验 → 解压 → 写入。
func TestInstallFullFlow(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	content := []byte("#!/bin/sh\necho fake suna\n")
	server := fakeRelease(t, content, false)
	withFakeRelease(t, server)

	var phases []InstallPhase
	installer := testInstaller()
	installer.OnProgress = func(p InstallProgress) { phases = append(phases, p.Phase) }

	if err := installer.Install(context.Background()); err != nil {
		t.Fatalf("Install() = %v, want nil", err)
	}

	// 二进制必须落在托管路径。
	path := filepath.Join(home, ".suna", "suna")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("installed binary missing: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("installed content = %q, want %q", got, content)
	}

	// 进度阶段必须完整。
	want := []InstallPhase{InstallDetecting, InstallDownload, InstallVerify, InstallUnpack, InstallDone}
	if len(phases) < len(want) {
		t.Fatalf("phases = %v, want at least %v", phases, want)
	}
	for i, phase := range want {
		if phases[i] != phase {
			t.Fatalf("phases[%d] = %v, want %v (all: %v)", i, phases[i], phase, phases)
		}
	}
}

// 校验失败必须拒绝安装，且不留下二进制。
func TestInstallRejectsBadChecksum(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	server := fakeRelease(t, []byte("fake"), true)
	withFakeRelease(t, server)

	installer := testInstaller()
	err := installer.Install(context.Background())
	if err == nil {
		t.Fatal("Install() = nil, want checksum error")
	}

	path := filepath.Join(home, ".suna", "suna")
	if runtime.GOOS == "windows" {
		path += ".exe"
	}
	if _, statErr := os.Stat(path); statErr == nil {
		t.Fatal("binary written despite checksum failure")
	}
}

// 下载失败时不能创建数据目录，避免留下空目录。
func TestInstallFailureLeavesNoTrace(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	// 指向一个必然 404 的地址。
	server := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(server.Close)
	withFakeRelease(t, server)

	installer := testInstaller()
	if err := installer.Install(context.Background()); err == nil {
		t.Fatal("Install() = nil, want error")
	}

	if _, err := os.Stat(filepath.Join(home, ".suna")); err == nil {
		t.Fatal("data directory created despite install failure")
	}
}

// asset 命名必须与 Runtime 的发版契约一致。
func TestAssetName(t *testing.T) {
	tests := []struct {
		goos, goarch string
		want         string
	}{
		{"darwin", "arm64", "suna-darwin-arm64.zip"},
		{"darwin", "amd64", "suna-darwin-amd64.zip"},
		{"windows", "amd64", "suna-windows-amd64.zip"},
		{"windows", "arm64", "suna-windows-arm64.zip"},
	}
	for _, tt := range tests {
		if got := assetName(tt.goos, tt.goarch); got != tt.want {
			t.Fatalf("assetName(%s,%s) = %q, want %q", tt.goos, tt.goarch, got, tt.want)
		}
	}
}
