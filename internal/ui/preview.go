package ui

import (
	"bytes"
	"image"
	"io"
	"os"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 图片预览的尺寸限制。
const (
	// previewMaxWidth 是预览图最大宽度，避免大图撑破消息区。
	previewMaxWidth float32 = 320
	// previewMaxHeight 是预览图最大高度。
	previewMaxHeight float32 = 240
	previewRadius    float32 = 8
	// 解码器会先分配原图，再缩小；同时限制读取字节数与解码像素数。
	previewMaxBytes  = 10 << 20
	previewMaxPixels = 24_000_000
)

// 位图跟随虚拟列表内的元素，不在全局缓存中留住离屏或已切换的会话图片。
type attachmentPreview struct {
	path   string
	info   os.FileInfo
	bitmap *ui.Bitmap
}

func (p *attachmentPreview) load(path string) *ui.Bitmap {
	if path == "" {
		*p = attachmentPreview{}
		return nil
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > previewMaxBytes {
		*p = attachmentPreview{}
		return nil
	}
	if p.path == path && p.info != nil && samePreviewFile(p.info, info) {
		return p.bitmap
	}
	*p = attachmentPreview{path: path, info: info, bitmap: decodePreview(path, info, int(previewMaxWidth*2))}
	return p.bitmap
}

func samePreviewFile(a, b os.FileInfo) bool {
	return os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime() == b.ModTime()
}

func previewBitmap(path string, maxSide int) *ui.Bitmap {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > previewMaxBytes {
		return nil
	}
	return decodePreview(path, info, maxSide)
}

func decodePreview(path string, expected os.FileInfo, maxSide int) *ui.Bitmap {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	// 打开后重新确认是同一个常规文件，不读取被替换成其他类型或目标的路径。
	if actual, err := f.Stat(); err != nil || !actual.Mode().IsRegular() || !samePreviewFile(expected, actual) {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(f, previewMaxBytes+1))
	if err != nil || len(data) > previewMaxBytes {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > previewMaxPixels/cfg.Height {
		return nil
	}
	bitmap, _ := ui.DecodeBitmapScaled(data, maxSide)
	return bitmap
}

func renderImageAttachment(c *ui.Context, theme Theme, ref mediaRef, viewer *imageViewer, sessionID string) {
	frame := ui.Column(c).AlignSelf(ui.Start)
	state := ui.Local(frame, "attachment-preview", func() attachmentPreview { return attachmentPreview{} })
	path := previewablePath(sessionID, ref)
	bitmap := state.load(path)
	if bitmap == nil {
		frame.Children(func() {
			ui.Text(c, mediaLabel(c.Locale(), ref, true)).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		})
		return
	}
	w, h := ui.ImageSize(bitmap)
	scale := min(previewMaxWidth/w, previewMaxHeight/h, 1)
	// 首帧让虚拟列表按确定的高度测量，不依赖图片元素的固有尺寸。
	drawW, drawH := w*scale, h*scale
	frame.Size(drawW, drawH).Radius(previewRadius).Border(1, nrgba(theme.Border))
	if viewer != nil {
		msg := locales.In(c.Locale())
		label := msg.ImagePreviewOpen(mediaLabel(c.Locale(), ref, false))
		frame.Role(ui.RoleButton).Label(label).Focusable().Cursor(ui.CursorPointer).Tooltip(label).
			OnClick(func() { viewer.show(c, ref, sessionID) })
	}
	frame.Children(func() {
		ui.Image(c, bitmap).Size(drawW, drawH).Fit(ui.Contain).Radius(previewRadius).
			Role(ui.RoleImage).Label(mediaLabel(c.Locale(), ref, false))
	})
}

const draftThumbSide = 48

// 草稿仍保留原文件发送，但预览不会解码无限大的图片。
func decodeDraftThumb(data []byte) *ui.Bitmap {
	if len(data) == 0 || len(data) > previewMaxBytes {
		return nil
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > previewMaxPixels/cfg.Height {
		return nil
	}
	bitmap, _ := ui.DecodeBitmapScaled(data, draftThumbSide*2)
	return bitmap
}

// drawThumb 按边长等比绘制缩略图。
func drawThumb(c *ui.Context, theme Theme, bitmap *ui.Bitmap, side float32) bool {
	if bitmap == nil {
		return false
	}
	w, h := ui.ImageSize(bitmap)
	if w <= 0 || h <= 0 {
		return false
	}
	scale := min(side/w, side/h)
	ui.Image(c, bitmap).
		Size(w*scale, h*scale).
		Radius(6).
		Border(1, nrgba(theme.Border))
	return true
}
