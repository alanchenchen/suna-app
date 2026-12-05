package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 标题栏内容要对齐原生窗口控件，而不是对齐整行。
//
// 不同 macOS 版本的红绿灯占高不同：bar.Height 小于设计高度时，
// 若仍按整行居中，宠物会比红绿灯低一截。
func TestTitleBarContentAlignsWithNativeControls(t *testing.T) {
	for _, tc := range []struct {
		name string
		bar  ui.TitleBar
	}{
		// 红绿灯占满设计高度：内容居中于整行。
		{"full height", ui.TitleBar{Height: 60, Left: 77, Bottom: 38}},
		// 红绿灯比设计高度矮：内容必须上移，与红绿灯同高。
		{"shorter controls", ui.TitleBar{Height: 41, Left: 77, Bottom: 26}},
		{"much shorter", ui.TitleBar{Height: 28, Left: 77, Bottom: 20}},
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
			// 控件中心是下边缘的一半（Bottom 包含控件高度与上下留白）。
			want := tc.bar.Bottom / 2
			// 允许按钮自身内边距带来的偏差。
			if diff := center - want; diff > 6 || diff < -6 {
				t.Fatalf("title bar content center = %.1f, want about %.1f (controls bottom %.1f)",
					center, want, tc.bar.Bottom)
			}
		})
	}
}
