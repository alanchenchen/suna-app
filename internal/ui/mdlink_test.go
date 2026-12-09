package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// 链接目标要按类型分流：远程、本机绝对路径、相对工作目录的路径。
//
// 期望值用 filepath 构造，不写死分隔符：Windows 上解析结果是反斜杠。
func TestResolveMDLink(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	// 绝对路径在不同平台上要各自合法：Windows 的 "/tmp/a.txt" 不是绝对路径。
	absPath := filepath.Join(t.TempDir(), "a.txt")
	absTarget := absPath
	relCWD := t.TempDir()
	relTarget, relWant := filepath.Join("docs", "a.md"), filepath.Join(relCWD, "docs", "a.md")
	fileTarget := "file://" + filepath.ToSlash(absPath)

	tests := []struct {
		name, target, cwd string
		wantExternal      string
		wantPath          string
	}{
		{"https", "https://example.com/a", "", "https://example.com/a", ""},
		{"mailto", "mailto:a@example.com", "", "mailto:a@example.com", ""},
		{"absolute", absTarget, "", "", absPath},
		{"relative", relTarget, relCWD, "", relWant},
		{"relative without cwd", relTarget, "", "", ""},
		{"home", "~/notes.md", "", "", filepath.Join(home, "notes.md")},
		{"file scheme", fileTarget, "", "", absPath},
		{"anchor", "#heading", relCWD, "", ""},
		{"unknown scheme", "ftp://example.com/a", "", "", ""},
		{"empty", "", relCWD, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveMDLink(tt.target, tt.cwd)
			if got.external != tt.wantExternal || got.path != tt.wantPath {
				t.Fatalf("resolveMDLink(%q, %q) = %+v, want external %q path %q",
					tt.target, tt.cwd, got, tt.wantExternal, tt.wantPath)
			}
		})
	}
}

// 拖入的文件路径要作为一段文本插入草稿，已有内容保留在后面。
func TestInsertPaths(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.txt")
	second := filepath.Join(dir, "b.txt")
	third := filepath.Join(dir, "c.txt")

	c := NewComposer()
	c.insertPaths([]string{first})
	if want := "`" + first + "`"; c.draft != want {
		t.Fatalf("draft = %q, want %q", c.draft, want)
	}
	c.insertPaths([]string{second, third})
	if want := "`" + first + "`\n`" + second + "` `" + third + "`"; c.draft != want {
		t.Fatalf("draft = %q, want %q", c.draft, want)
	}
	if !c.focus {
		t.Fatal("inserted path must take focus")
	}

	empty := NewComposer()
	empty.focus = false
	empty.insertPaths(nil)
	if empty.draft != "" || empty.focus {
		t.Fatalf("empty insert changed state: draft=%q focus=%v", empty.draft, empty.focus)
	}
}
