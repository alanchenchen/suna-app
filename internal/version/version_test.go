package version

import "testing"

func TestIsUpdateRelaunch(t *testing.T) {
	for _, tc := range []struct {
		current string
		args    []string
		want    bool
	}{
		{"2.0.0", []string{"--suna-app-update=2.0.0"}, true},
		{"2.0.0-rc.1", []string{"--suna-app-update=2.0.0-rc.1"}, true},
		{"2.0.0", nil, false},
		{"2.0.0", []string{"--suna-app-update=1.0.0"}, false},
		{"2.0.0", []string{"--suna-app-update=2.0.0", "--runtime-version=v1.0.0"}, false},
		{"dev", []string{"--suna-app-update=dev"}, false},
		{"2.0", []string{"--suna-app-update=2.0"}, false},
	} {
		if got := IsUpdateRelaunch(tc.args, tc.current); got != tc.want {
			t.Errorf("IsUpdateRelaunch(%q, %q) = %v, want %v", tc.args, tc.current, got, tc.want)
		}
	}
}
