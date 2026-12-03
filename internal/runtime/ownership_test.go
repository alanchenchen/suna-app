package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

// withStubs 替换探测依赖，返回恢复函数。
func withStubs(t *testing.T, home string, pathHit string, existing map[string]bool) {
	t.Helper()
	origLookPath := lookPath
	origHome := userHomeDir
	origWellKnown := wellKnownPaths

	lookPath = func(string) (string, error) {
		if pathHit == "" {
			return "", os.ErrNotExist
		}
		return pathHit, nil
	}
	userHomeDir = func() (string, error) { return home, nil }
	wellKnownPaths = func() []string {
		paths := make([]string, 0, len(existing))
		for p := range existing {
			paths = append(paths, p)
		}
		return paths
	}
	t.Cleanup(func() {
		lookPath = origLookPath
		userHomeDir = origHome
		wellKnownPaths = origWellKnown
	})
}

func managedBinaryNameForTest() string {
	if isWindows() {
		return "suna.exe"
	}
	return "suna"
}

// withFiles 创建临时 home 下的占位文件，返回 home 路径。
func withFiles(t *testing.T, files ...string) string {
	t.Helper()
	home := t.TempDir()
	for _, name := range files {
		path := filepath.Join(home, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fake binary"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// 用户手动装的 Runtime 优先于 App 托管的，且永远不被覆盖。
func TestDetectPrefersUserRuntime(t *testing.T) {
	home := withFiles(t, filepath.Join(".suna", managedBinaryNameForTest()))
	withStubs(t, home, "/usr/local/bin/suna", nil)

	ownership, path := Detect()
	if ownership != OwnershipUser {
		t.Fatalf("Detect() ownership = %v, want user", ownership)
	}
	if path != "/usr/local/bin/suna" {
		t.Fatalf("Detect() path = %q, want PATH hit", path)
	}
}

// 常见安装位置也属于用户自己装的。
func TestDetectWellKnownIsUser(t *testing.T) {
	home := withFiles(t, filepath.Join(".suna", managedBinaryNameForTest()))
	wellKnown := filepath.Join(home, "go/bin/suna")
	if err := os.MkdirAll(filepath.Dir(wellKnown), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wellKnown, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	withStubs(t, home, "", map[string]bool{wellKnown: true})

	ownership, _ := Detect()
	if ownership != OwnershipUser {
		t.Fatalf("Detect() ownership = %v, want user", ownership)
	}
}

// 只有托管目录里有才判定为 App 装。
func TestDetectManaged(t *testing.T) {
	home := withFiles(t, filepath.Join(".suna", managedBinaryNameForTest()))
	withStubs(t, home, "", nil)

	ownership, path := Detect()
	if ownership != OwnershipApp {
		t.Fatalf("Detect() ownership = %v, want app", ownership)
	}
	if want := filepath.Join(home, ".suna", managedBinaryNameForTest()); path != want {
		t.Fatalf("Detect() path = %q, want %q", path, want)
	}
}

// 都没有时返回 none，触发引导安装。
func TestDetectNone(t *testing.T) {
	home := t.TempDir()
	withStubs(t, home, "", nil)

	ownership, path := Detect()
	if ownership != OwnershipNone || path != "" {
		t.Fatalf("Detect() = (%v, %q), want (none, empty)", ownership, path)
	}
}

// 托管路径必须与 Runtime 数据目录同根，不引入嵌套目录。
func TestManagedBinaryPathUnderDataDir(t *testing.T) {
	home := t.TempDir()
	withStubs(t, home, "", nil)

	want := filepath.Join(home, ".suna", managedBinaryNameForTest())
	if got := managedBinaryPath(); got != want {
		t.Fatalf("managedBinaryPath() = %q, want %q", got, want)
	}
	if got := DataDir(); got != filepath.Join(home, ".suna") {
		t.Fatalf("DataDir() = %q, want %q", got, filepath.Join(home, ".suna"))
	}
}
