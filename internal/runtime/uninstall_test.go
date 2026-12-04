//go:build darwin || windows

package runtime

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestUninstallFiles(t *testing.T) {
	for _, tc := range []struct {
		name    string
		all     bool
		arrange func(*testing.T, string)
		busy    bool
		want    error
	}{
		{name: "keep shared data"},
		{name: "explicitly remove shared data", all: true},
		{name: "busy", all: true, busy: true, want: ErrRuntimeInUse},
		{name: "legacy binary", all: true, want: ErrRuntimeUnverified, arrange: func(t *testing.T, bin string) {
			if err := os.Remove(filepath.Join(filepath.Dir(bin), receiptName)); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "changed contents", want: ErrRuntimeUnverified, arrange: func(t *testing.T, bin string) {
			writeFixture(t, bin, "new content")
		}},
		{name: "self installed entry in PATH", all: true, want: ErrRuntimeUnverified, arrange: func(t *testing.T, bin string) {
			t.Setenv("PATH", filepath.Dir(bin))
		}},
		{name: "nested TUI install", all: true, want: ErrRuntimeUnverified, arrange: func(t *testing.T, bin string) {
			writeFixture(t, filepath.Join(filepath.Dir(bin), "bin", filepath.Base(bin)), "TUI binary")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home := t.TempDir()
			withStubs(t, home, "", nil)
			bin := managedBinaryPath()
			data := filepath.Dir(bin)
			config := filepath.Join(data, "config.toml")
			outside := filepath.Join(home, "bin", filepath.Base(bin))
			writeFixture(t, config, "user config")
			writeFixture(t, outside, "external TUI")
			writeFixture(t, bin, "App-installed runtime")
			p, err := stageInstallReceipt(bin, fmt.Sprintf("%x", sha256.Sum256([]byte("App-installed runtime"))))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(p, filepath.Join(data, receiptName)); err != nil {
				t.Fatal(err)
			}
			if tc.arrange != nil {
				tc.arrange(t, bin)
			}
			err = uninstallFiles(bin, tc.all, func() error {
				if tc.busy {
					return ErrRuntimeInUse
				}
				return nil
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("uninstall: %v; want %v", err, tc.want)
			}
			assertPinnedBinary(t, outside, "external TUI")
			if tc.want != nil {
				assertPinnedBinary(t, config, "user config")
				if _, err := os.Lstat(bin); err != nil {
					t.Fatal(err)
				}
				return
			}
			for _, path := range []string{bin, filepath.Join(data, receiptName)} {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					t.Fatalf("not removed: %s: %v", path, err)
				}
			}
			if tc.all {
				if _, err := os.Lstat(data); !os.IsNotExist(err) {
					t.Fatalf("data not removed: %v", err)
				}
			} else {
				assertPinnedBinary(t, config, "user config")
			}
		})
	}
}

func TestUninstallRefusesLinkedRoot(t *testing.T) {
	home, outside := t.TempDir(), t.TempDir()
	withStubs(t, home, "", nil)
	config := filepath.Join(outside, "config.toml")
	writeFixture(t, config, "user config")
	if err := os.Symlink(outside, filepath.Join(home, ".suna")); err != nil {
		t.Skip(err)
	}
	if err := uninstallFiles(managedBinaryPath(), true, func() error { return nil }); !errors.Is(err, ErrRuntimeUnverified) {
		t.Fatalf("unexpected result: %v", err)
	}
	assertPinnedBinary(t, config, "user config")
}

func TestUninstallRefusesLinkedContent(t *testing.T) {
	home, outside := t.TempDir(), t.TempDir()
	withStubs(t, home, "", nil)
	bin := managedBinaryPath()
	config := filepath.Join(filepath.Dir(bin), "config.toml")
	foreign := filepath.Join(outside, "notes.txt")
	writeFixture(t, config, "user config")
	writeFixture(t, foreign, "unrelated file")
	if err := os.Symlink(outside, filepath.Join(filepath.Dir(bin), "attachments")); err != nil {
		t.Skip(err)
	}
	if err := uninstallFiles(bin, true, func() error { return nil }); !errors.Is(err, ErrRuntimeUnverified) {
		t.Fatalf("unexpected result: %v", err)
	}
	assertPinnedBinary(t, config, "user config")
	assertPinnedBinary(t, foreign, "unrelated file")
}

func TestUninstallLeavesFilesChangedAfterPlanning(t *testing.T) {
	for _, replace := range []bool{false, true} {
		t.Run(fmt.Sprintf("replace=%v", replace), func(t *testing.T) {
			home := t.TempDir()
			withStubs(t, home, "", nil)
			bin := managedBinaryPath()
			dir := filepath.Join(filepath.Dir(bin), "attachments")
			old := filepath.Join(dir, "previous.png")
			writeFixture(t, old, "previous attachment")
			newPath := filepath.Join(dir, "late.png")
			if replace {
				newPath = old
			}
			err := uninstallFiles(bin, true, func() error {
				if replace {
					// 先移走旧文件，确保原 inode 未被重用。
					if err := os.Rename(old, filepath.Join(home, "previous.png")); err != nil {
						t.Fatal(err)
					}
				}
				writeFixture(t, newPath, "new attachment")
				return nil
			})
			if err == nil {
				t.Fatal("expected shared-data cleanup to stop on a change")
			}
			assertPinnedBinary(t, newPath, "new attachment")
		})
	}
}

func TestInstallReceiptCoversPublishedBinary(t *testing.T) {
	withStubs(t, t.TempDir(), "", nil)
	withFakeRelease(t, fakeRelease(t, []byte("verified runtime"), false))
	if err := testInstaller().Install(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := uninstallFiles(managedBinaryPath(), false, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(managedBinaryPath()); !os.IsNotExist(err) {
		t.Fatalf("installed file left behind: %v", err)
	}
}

func writeFixture(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
}
