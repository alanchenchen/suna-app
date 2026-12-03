package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestCenterSettingsBounds(t *testing.T) {
	restored := mygo.Rectangle{X: 1400, Y: 90, Width: 560, Height: 680}
	for _, tc := range []struct {
		name   string
		parent mygo.Rectangle
		area   mygo.Rectangle
		want   mygo.Rectangle
	}{
		{"main window center", mygo.Rectangle{X: 100, Y: 90, Width: 720, Height: 860}, mygo.Rectangle{Width: 1440, Height: 900}, mygo.Rectangle{X: 180, Y: 180, Width: 560, Height: 680}},
		{"screen to the left", mygo.Rectangle{X: -1240, Y: 100, Width: 800, Height: 800}, mygo.Rectangle{X: -1440, Y: 24, Width: 1440, Height: 970}, mygo.Rectangle{X: -1120, Y: 160, Width: 560, Height: 680}},
		{"respect usable screen edges", mygo.Rectangle{X: 20, Y: 290, Width: 400, Height: 600}, mygo.Rectangle{X: 0, Y: 24, Width: 1440, Height: 840}, mygo.Rectangle{X: 0, Y: 184, Width: 560, Height: 680}},
		{"no main bounds", mygo.Rectangle{}, mygo.Rectangle{Width: 1440, Height: 900}, restored},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := centerSettingsBounds(tc.parent, restored, tc.area); got != tc.want {
				t.Fatalf("centerSettingsBounds = %+v, want %+v", got, tc.want)
			}
		})
	}
}
