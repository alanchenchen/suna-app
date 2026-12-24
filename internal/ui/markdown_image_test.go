package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Markdown 回复里的本地图片渲染成可点击的卡片：按 cwd 解析相对路径，
// 点击打开查看器，缺失文件退回 alt 文字；换会话清掉位图缓存。
func TestMarkdownImageCardOpensViewer(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "chart.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1600, 900))); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	theme := LightTheme()
	v := NewTimelineView()
	v.SetTheme(theme)
	v.SetCWD(func() string { return dir })
	v.locale = LangEnglish
	v.sessionID = "session-1"
	const src = "Intro text stays.\n\n![Chart](chart.png)\n\n![Missing](missing.png)\n\nA remote one ![Remote](https://example.com/a.png).\n"
	tt := ui.NewTesterWith(func(c *ui.Context) {
		c.SetTheme(mygoTheme(theme))
		v.viewer.collect()
		ui.Column(c).Fill().Children(func() {
			markdown.View(c, src, &v.md)
			v.viewer.view(c, theme)
		})
	}, 600, 520, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetLocale(LangEnglish)

	openLabel := locales.In(LangEnglish).ImagePreviewOpen(mediaLabel(LangEnglish, mediaRef{Name: "Chart"}, false))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		tt.Frame()
		if _, ok := tt.AccessByRole(ui.RoleButton, openLabel); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, openLabel); !ok {
		t.Fatalf("image card missing: %q", tt.Texts())
	}
	if !tt.HasText("Intro text stays.") || !tt.HasText("Missing") || !tt.HasText("[Remote]") {
		t.Fatalf("non-image content or fallbacks lost: %q", tt.Texts())
	}
	thumb := decisionAccess(t, tt, ui.RoleButton, openLabel).Bounds
	if thumb.W <= 0 || thumb.W > mdImageMaxWidth || thumb.H > mdImageMaxHeight || thumb.W != thumb.H*16/9 {
		t.Fatalf("thumbnail is not aspect-fit within limits: %+v", thumb)
	}

	workspaceClick(t, tt, openLabel)
	deadline = time.Now().Add(2 * time.Second)
	for v.viewer.bitmap == nil && time.Now().Before(deadline) {
		tt.Frame()
		time.Sleep(2 * time.Millisecond)
	}
	if !v.viewer.open || v.viewer.bitmap == nil {
		t.Fatal("clicking the image did not open the viewer")
	}
	tt.Key(0, ui.KeyEscape)
	if v.viewer.open {
		t.Fatal("Escape did not close the viewer")
	}

	if len(v.images) == 0 {
		t.Fatal("decoded image was not cached")
	}
	v.resetHistory()
	if len(v.images) != 0 {
		t.Fatalf("resetHistory kept %d cached bitmaps", len(v.images))
	}
}
