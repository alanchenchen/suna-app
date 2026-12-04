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
)

func TestChatImageViewerOpensFitsAndCloses(t *testing.T) {
	a, _ := connectFake(t)
	if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "wide.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, image.NewRGBA(image.Rect(0, 0, 1200, 600))); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := a.SendChatMessage(t.Context(), a.CurrentSessionID(), "", "picture", messageParts("A wide photo", []attachment{{Path: path, Name: filepath.Base(path)}})); err != nil {
		t.Fatal(err)
	}
	screen := NewScreen(a, LightTheme())
	tt := ui.NewTester(screen.View, 520, 620)
	tt.SetLocale("en")
	msg := locales.In("en")
	name := mediaLabel("en", mediaRef{Name: "wide.png"}, false)
	label := msg.ImagePreviewOpen(name)
	thumb := decisionAccess(t, tt, ui.RoleButton, label)
	if !thumb.Focusable || screen.tl.viewer.bitmap != nil || screen.tl.viewer.loading != nil {
		t.Fatal("thumbnail should be accessible without loading a large bitmap")
	}
	open := func() {
		workspaceClick(t, tt, label)
		deadline := time.Now().Add(2 * time.Second)
		for screen.tl.viewer.bitmap == nil && time.Now().Before(deadline) {
			tt.Frame()
			time.Sleep(time.Millisecond)
		}
		img := decisionAccess(t, tt, ui.RoleImage, name)
		if !screen.tl.viewer.open || img.Bounds.W <= thumb.Bounds.W || img.Bounds.W > 520 || img.Bounds.H*2 != img.Bounds.W {
			t.Fatalf("large image did not fit: %+v (thumbnail %+v)", img.Bounds, thumb.Bounds)
		}
	}
	open()
	tt.Key(0, ui.KeyEscape)
	if screen.tl.viewer.open || screen.tl.viewer.bitmap != nil {
		t.Fatal("Escape did not close and release the preview")
	}
	open()
	tt.ClickAt(5, 5)
	if screen.tl.viewer.open || screen.tl.viewer.bitmap != nil {
		t.Fatal("clicking the backdrop did not close and release the preview")
	}
}

func TestImageViewerDiscardsResultAfterClose(t *testing.T) {
	result := make(chan *ui.Bitmap, 1)
	v := imageViewer{open: true, loading: result}
	v.close()
	result <- new(ui.Bitmap)
	v.collect()
	if v.open || v.loading != nil || v.bitmap != nil {
		t.Fatal("late result recreated a closed preview")
	}
}
