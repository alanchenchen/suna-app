package main

import (
	"strings"
	"testing"
)

func TestParseTagObject(t *testing.T) {
	const header = "object abc\ntype commit\ntag v1.2.3\ntagger Test\n\n"
	cases := []struct {
		name, app, body, pin, notes string
		valid                       bool
	}{
		{"stable", "v1.2.3", "Release notes\n\nRuntime-Version: v4.5.6\n", "v4.5.6", "Release notes\n", true},
		{"prerelease", "v1.2.3-rc.1", "Notes\nRuntime-Version: v0.0.1\n", "v0.0.1", "Notes\n", true},
		{"signed", "v1.2.3", "Notes\n\nRuntime-Version: v1.2.3\n-----BEGIN SSH SIGNATURE-----\nsignature\n-----END SSH SIGNATURE-----\n", "v1.2.3", "Notes\n", true},
		{"missing", "v1.2.3", "Notes\n", "", "", false},
		{"duplicate", "v1.2.3", "Notes\nRuntime-Version: v1.2.3\nRuntime-Version: v1.2.3\n", "", "", false},
		{"duplicate case", "v1.2.3", "Notes\nruntime-version: v2.0.0\nRuntime-Version: v1.2.3\n", "", "", false},
		{"not final", "v1.2.3", "Notes\nRuntime-Version: v1.2.3\nmore notes\n", "", "", false},
		{"unstable", "v1.2.3", "Notes\nRuntime-Version: v1.2.3-rc.1\n", "", "", false},
		{"build metadata", "v1.2.3", "Notes\nRuntime-Version: v1.2.3+build\n", "", "", false},
		{"leading zero", "v1.2.3", "Notes\nRuntime-Version: v01.2.3\n", "", "", false},
		{"no v", "v1.2.3", "Notes\nRuntime-Version: 1.2.3\n", "", "", false},
		{"empty notes", "v1.2.3", "Runtime-Version: v1.2.3\n", "", "", false},
		{"bad spacing", "v1.2.3", "Notes\nRuntime-Version:  v1.2.3\n", "", "", false},
		{"bad app", "v01.2.3", "Notes\nRuntime-Version: v1.2.3\n", "", "", false},
		{"bad app metadata", "v1.2.3+build", "Notes\nRuntime-Version: v1.2.3\n", "", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pin, notes, err := parseTagObject(tc.app, []byte(header+tc.body))
			if (err == nil) != tc.valid || (tc.valid && (pin != tc.pin || notes != tc.notes)) {
				t.Fatalf("pin=%q notes=%q err=%v", pin, notes, err)
			}
		})
	}
	if _, _, err := parseTagObject("v1.2.3", []byte(strings.Repeat("x", 20))); err == nil {
		t.Fatal("accepted malformed tag object")
	}
}
