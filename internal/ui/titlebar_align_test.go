package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 标题栏内容要对齐原生窗口控件的中心。
//
// bar.Height 是控件所在那条带的高度，控件中心在它的中点；
// bar.Bottom 只是控件下边缘，拿它当中心会把内容顶得比控件高。
func TestTitleBarContentAlignsWithNativeControls(t *testing.T) {
	for _, tc := range []struct {
		name string
		bar  ui.TitleBar
	}{
		// 控件带占满设计高度。
		{"full height", ui.TitleBar{Height: 60, Left: 77, Bottom: 38}},
		// 控件带比设计高度矮：内容必须上移，与控件带同中心。
		{"shorter strip", ui.TitleBar{Height: 58, Left: 77, Bottom: 35}},
		{"much shorter", ui.TitleBar{Height: 41, Left: 77, Bottom: 26}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := connectFake(t)
			if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
				t.Fatal(err)
			}
			s := NewScreen(a, LightTheme())
			tt := ui.NewTesterWith(s.View, 720, 400, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			tt.SetLocale("en")
			tt.SetTitleBar(tc.bar)
			tt.Frame()

			// 找到标题栏里的元素（设置按钮），检查它的垂直中心。
			msg := locales.In("en")
			r, ok := tt.Find(msg.ActionSettings())
			if !ok {
				t.Fatalf("settings button not found: %q", tt.Texts())
			}
			center := r.Y + r.H/2
			want := tc.bar.Height / 2
			// 允许按钮自身内边距带来的偏差。
			if diff := center - want; diff > 6 || diff < -6 {
				t.Fatalf("title bar content center = %.1f, want about %.1f (controls strip %.1f)",
					center, want, tc.bar.Height)
			}
		})
	}
}
