package ui

import (
	"os"
	"path/filepath"
	"testing"
)

// 链接目标要按类型分流：远程、本机绝对路径、相对工作目录的路径。
func TestResolveMDLink(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, target, cwd string
		wantExternal      string
		wantPath          string
	}{
		{"https", "https://example.com/a", "", "https://example.com/a", ""},
		{"mailto", "mailto:a@example.com", "", "mailto:a@example.com", ""},
		{"absolute", "/tmp/a.txt", "", "", "/tmp/a.txt"},
		{"relative", "docs/a.md", "/work", "", "/work/docs/a.md"},
		{"relative without cwd", "docs/a.md", "", "", ""},
		{"home", "~/notes.md", "", "", filepath.Join(home, "notes.md")},
		{"file scheme", "file:///tmp/b.txt", "", "", "/tmp/b.txt"},
		{"anchor", "#heading", "/work", "", ""},
		{"unknown scheme", "ftp://example.com/a", "", "", ""},
		{"empty", "", "/work", "", ""},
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
	c := NewComposer()
	c.insertPaths([]string{"/tmp/a.txt"})
	if c.draft != "`/tmp/a.txt`" {
		t.Fatalf("draft = %q", c.draft)
	}
	c.insertPaths([]string{"/tmp/b.txt", "/tmp/c.txt"})
	if want := "`/tmp/a.txt`\n`/tmp/b.txt` `/tmp/c.txt`"; c.draft != want {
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
