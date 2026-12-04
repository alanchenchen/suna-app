package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestChangelogNotes(t *testing.T) {
	const changelog = `# Changelog

Intro.

## 0.2.0

- Newer.

## [0.1.0](https://example.com/0.1.0) - 2026-12-04

- First release.
- Another line.

## 0.0.9

- Old.
`
	for _, tc := range []struct {
		name, version, want string
		valid               bool
	}{
		{"plain heading", "0.2.0", "- Newer.\n", true},
		{"keep a changelog heading", "0.1.0", "- First release.\n- Another line.\n", true},
		{"v prefix", "v0.2.0", "- Newer.\n", true},
		{"missing", "9.9.9", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := changelogNotes(changelog, tc.version)
			if (err == nil) != tc.valid || (tc.valid && got != tc.want) {
				t.Fatalf("notes=%q err=%v", got, err)
			}
		})
	}
}

func TestReadReleaseInfo(t *testing.T) {
	dir := t.TempDir()
	write := func(body string) string {
		t.Helper()
		path := filepath.Join(dir, "info.json")
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, tc := range []struct {
		name, body string
		valid      bool
	}{
		{"stable", `{"version":"1.2.3","runtime_version":"v4.5.6"}`, true},
		{"unstable runtime", `{"version":"1.2.3","runtime_version":"v4.5.6-rc.1"}`, false},
		{"missing runtime", `{"version":"1.2.3"}`, false},
		{"not json", `nope`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := write(tc.body)
			info, err := readReleaseInfo(path)
			if (err == nil) != tc.valid {
				t.Fatalf("err=%v", err)
			}
			if tc.valid && (info.Version != "1.2.3" || info.RuntimeVersion != "v4.5.6") {
				t.Fatalf("info=%+v", info)
			}
		})
	}
}

func TestCheckRelease(t *testing.T) {
	// 版本在提交时就写死：tag 只给这次提交命名，CI 不改写文件。
	const changelog = "# Changelog\n\n## 1.2.3-rc.1\n\n- Prerelease notes.\n\n## 1.2.3\n\n- Notes.\n"
	for _, tc := range []struct {
		name, tag, configVersion, infoVersion, infoRuntime string
		valid                                              bool
	}{
		{"matches", "v1.2.3", "1.2.3", "1.2.3", "v4.5.6", true},
		{"prerelease tag", "v1.2.3-rc.1", "1.2.3-rc.1", "1.2.3-rc.1", "v4.5.6", true},
		{"config mismatch", "v1.2.3", "1.2.2", "1.2.3", "v4.5.6", false},
		{"info mismatch", "v1.2.3", "1.2.3", "1.2.2", "v4.5.6", false},
		{"unstable runtime", "v1.2.3", "1.2.3", "1.2.3", "v4.5.6-rc.1", false},
		{"bad tag", "1.2.3", "1.2.3", "1.2.3", "v4.5.6", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			write := func(name, body string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			write("mygo.json", `{"name":"Suna","version":"`+tc.configVersion+`"}`)
			write(releaseInfoName, `{"version":"`+tc.infoVersion+`","runtime_version":"`+tc.infoRuntime+`"}`)
			write(changelogName, changelog)
			t.Chdir(dir)
			info, err := checkRelease(tc.tag)
			if (err == nil) != tc.valid {
				t.Fatalf("err=%v", err)
			}
			if tc.valid && info.RuntimeVersion != tc.infoRuntime {
				t.Fatalf("runtime=%q", info.RuntimeVersion)
			}
		})
	}
}

func TestWriteReleaseInfo(t *testing.T) {
	dir := t.TempDir()
	if err := writeReleaseInfo(dir, "1.2.3", "v4.5.6"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, releaseInfoName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"runtime_version": "v4.5.6"`) {
		t.Fatalf("unexpected info: %s", data)
	}
}
