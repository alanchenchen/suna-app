package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUninstallAppFilesKeepsUserFiles(t *testing.T) {
	base := t.TempDir()
	logs := filepath.Join(base, "Suna", "logs")
	if err := os.MkdirAll(logs, 0o700); err != nil {
		t.Fatal(err)
	}
	owned := []string{"Suna/window-state.json", "Suna/locale", "Suna/logs/crash.log"}
	notes := filepath.Join(base, "Suna", "notes.txt")
	for _, path := range append([]string{notes}, absoluteFiles(base, owned)...) {
		if err := os.WriteFile(path, []byte("keep or clear only by name"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := cleanAppConfig(root, true); err != nil {
		t.Fatal(err)
	}
	for _, name := range owned {
		if _, err := root.Lstat(filepath.FromSlash(name)); !os.IsNotExist(err) {
			t.Errorf("App file not removed: %s: %v", name, err)
		}
	}
	if _, err := os.Stat(notes); err != nil {
		t.Fatalf("unrelated file was not preserved: %v", err)
	}
}

func TestUninstallAppFilesRefusesLinkedLogs(t *testing.T) {
	base, outside := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(base, "Suna"), 0o700); err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(outside, "crash.log")
	if err := os.WriteFile(log, []byte("unrelated log"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(base, "Suna", "logs")); err != nil {
		t.Skip(err)
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := cleanAppConfig(root, true); err == nil {
		t.Fatal("expected cleanup to refuse a linked log directory")
	}
	if data, err := os.ReadFile(log); err != nil || string(data) != "unrelated log" {
		t.Fatalf("external log changed: %q, %v", data, err)
	}
}

func absoluteFiles(base string, names []string) []string {
	paths := make([]string, 0, len(names))
	for _, name := range names {
		paths = append(paths, filepath.Join(base, filepath.FromSlash(name)))
	}
	return paths
}
