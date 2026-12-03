package main

import (
	"path/filepath"
	"testing"
)

func TestMacBundlePath(t *testing.T) {
	installed := filepath.FromSlash("/Applications/Suna.app/Contents/MacOS/Suna")
	for _, tc := range []struct {
		name string
		exe  string
		want string
	}{
		{"installed", installed, filepath.FromSlash("/Applications/Suna.app")},
		{"custom folder", filepath.FromSlash("/Users/me/Apps/Suna.app/Contents/MacOS/Suna"), filepath.FromSlash("/Users/me/Apps/Suna.app")},
		{"translocated", filepath.FromSlash("/private/var/folders/x/AppTranslocation/ABC/d/Suna.app/Contents/MacOS/Suna"), ""},
		{"not a bundle", filepath.FromSlash("/Users/me/suna-app/Suna"), ""},
		{"wrong executable", filepath.FromSlash("/Applications/Suna.app/Contents/MacOS/Other"), ""},
		{"missing Contents", filepath.FromSlash("/Applications/Suna.app/MacOS/Suna"), ""},
		{"relative", filepath.FromSlash("Suna.app/Contents/MacOS/Suna"), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := macBundlePath(tc.exe)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("macBundlePath(%q) = %q, want error", tc.exe, got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("macBundlePath(%q) = %q, %v; want %q", tc.exe, got, err, tc.want)
			}
		})
	}
}
