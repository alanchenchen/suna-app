//go:build integration

package runtime

import (
	"context"
	"debug/macho"
	"debug/pe"
	"os"
	"os/exec"
	goruntime "runtime"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// TestPairedRuntime 只在 release CI 上运行已发布的 Runtime，不使用本机安装的版本。
func TestPairedRuntime(t *testing.T) {
	want := os.Getenv("SUNA_APP_PAIRED_RUNTIME_PLATFORM")
	if want == "" {
		t.Skip("pinned Runtime smoke is opt-in on GitHub Actions release runners")
	}
	if os.Getenv("GITHUB_ACTIONS") != "true" {
		t.Fatal("pinned Runtime smoke requires GitHub Actions")
	}
	tag := os.Getenv("SUNA_APP_PAIRED_RUNTIME_VERSION")
	if !StableReleaseTag(tag) {
		t.Fatalf("SUNA_APP_PAIRED_RUNTIME_VERSION must be a canonical stable release tag, got %q", tag)
	}
	oldTag := pairedReleaseTag
	pairedReleaseTag = tag
	t.Cleanup(func() { pairedReleaseTag = oldTag })
	goos, goarch := goruntime.GOOS, goruntime.GOARCH
	asset := assetName(goos, goarch)
	nativeArch := map[string]string{"amd64": "X64", "arm64": "ARM64"}[goarch]
	if host := os.Getenv("RUNNER_ARCH"); want != goos+"/"+goarch || asset == "" || host != nativeArch {
		t.Fatalf("expected native %s, got Go %s/%s on runner %s", want, goos, goarch, host)
	}

	home := t.TempDir()
	isolatePairedRuntime(t, home)
	binary := managedBinaryPath()
	if !strings.HasPrefix(binary, home+string(os.PathSeparator)) {
		t.Fatalf("managed Runtime path %q is outside the temporary home", binary)
	}

	// 用真实安装器下载 pinned archive，并在解包之前用官方 checksums.txt 校验 SHA-256。
	// 只禁用用户安装探测，安装路径、下载、校验与解包逻辑保持不变。
	oldLookPath, oldWellKnownPaths := lookPath, wellKnownPaths
	lookPath = func(string) (string, error) { return "", exec.ErrNotFound }
	wellKnownPaths = func() []string { return nil }
	t.Cleanup(func() { lookPath, wellKnownPaths = oldLookPath, oldWellKnownPaths })

	installer := NewInstaller()
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	if err := installer.Install(ctx); err != nil {
		t.Fatalf("install pinned Runtime %s (%s): %v", tag, asset, err)
	}
	t.Logf("SHA-256 verified: %s/%s", tag, asset)
	assertPairedRuntimeArch(t, binary, goos, goarch)

	// 产物下载是唯一外网操作。子进程没有 provider 配置或凭据；HTTP(S) 代理指向不可用的本地端口，
	// 防止意外的 HTTP 请求出网。协议 smoke 本身只使用 loopback 与只读请求。
	for _, key := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY"} {
		t.Setenv(key, "http://127.0.0.1:0")
	}

	// 即使 Launch 或握手失败，也用隔离环境中的公开 stop 命令清理 detached daemon。
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, binary, "stop")
		cmd.Dir = home
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Errorf("stop paired Runtime: %v: %s", err, output)
		}
	})

	smoke, stopSmoke := context.WithTimeout(t.Context(), 30*time.Second)
	defer stopSmoke()
	serve, err := Launch(smoke, binary)
	if err != nil {
		t.Fatalf("launch pinned Runtime: %v", err)
	}
	if serve.PID <= 0 {
		t.Fatalf("suna serve reported invalid PID %d", serve.PID)
	}
	conn, hello, err := Dial(smoke, serve.TCPEndpoint, "Suna App release smoke", "ci")
	if err != nil {
		t.Fatalf("runtime.hello at %s: %v", serve.TCPEndpoint, err)
	}
	defer conn.Close()
	if hello.RuntimeVersion != tag || hello.Transport != "tcp" {
		t.Fatalf("runtime.hello identified %q over %q, want %q over tcp", hello.RuntimeVersion, hello.Transport, tag)
	}

	// Dial 已校验 App 必需的 catalog；session.list 验证握手后的 NDJSON 往返，不创建会话或启动模型。
	var list protocol.SessionListResult
	if err := conn.CallInto(smoke, protocol.MethodSessionList, protocol.SessionListParams{}, &list); err != nil {
		t.Fatalf("session.list: %v", err)
	}
	if list.Sessions == nil || len(list.Sessions) != 0 {
		t.Fatalf("session.list: expected an empty sessions array in the temporary home, got %d entries (nil=%t)", len(list.Sessions), list.Sessions == nil)
	}
	t.Logf("runtime.hello and session.list passed over %s", serve.TCPEndpoint)
}

func isolatePairedRuntime(t *testing.T, home string) {
	t.Helper()
	// 保留 Windows 进程启动所需变量和 Actions 的进程回收标记，其余环境不传入 Runtime。
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		switch strings.ToUpper(key) {
		case "", "SYSTEMROOT", "WINDIR", "RUNNER_TRACKING_ID":
			continue
		}
		t.Setenv(key, "")
	}
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, home)
	}
	if actual, err := os.UserHomeDir(); err != nil || actual != home {
		t.Fatalf("Runtime home isolation failed: got %q, want %q (%v)", actual, home, err)
	}
}

// 校验二进制架构，而不是信任文件名或依赖宿主的模拟层成功启动。
func assertPairedRuntimeArch(t *testing.T, binary, goos, goarch string) {
	t.Helper()
	switch goos {
	case "darwin":
		f, err := macho.Open(binary)
		if err != nil {
			t.Fatalf("read Runtime Mach-O: %v", err)
		}
		defer f.Close()
		want := map[string]macho.Cpu{"amd64": macho.CpuAmd64, "arm64": macho.CpuArm64}[goarch]
		if f.Cpu != want {
			t.Fatalf("Runtime Mach-O CPU = %s, want %s", f.Cpu, want)
		}
	case "windows":
		f, err := pe.Open(binary)
		if err != nil {
			t.Fatalf("read Runtime PE: %v", err)
		}
		defer f.Close()
		want := map[string]uint16{"amd64": pe.IMAGE_FILE_MACHINE_AMD64, "arm64": pe.IMAGE_FILE_MACHINE_ARM64}[goarch]
		if f.Machine != want {
			t.Fatalf("Runtime PE machine = %#x, want %#x", f.Machine, want)
		}
	}
}
