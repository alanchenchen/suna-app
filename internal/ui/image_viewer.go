package ui

import (
	"image/color"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

const viewerMaxSide = 1600

// imageViewer 只在用户主动打开时解码本地文件。工作线程不写视图状态；
// 关闭即丢弃位图，尚在解码的结果也不会重新打开预览。一次只解码一张。
type imageViewer struct {
	ref     mediaRef
	open    bool
	bitmap  *ui.Bitmap
	loading <-chan *ui.Bitmap
}

func (v *imageViewer) show(c *ui.Context, ref mediaRef, sessionID string) {
	path := previewablePath(sessionID, ref)
	if path == "" || v.open || v.loading != nil {
		return
	}
	v.ref, v.open = ref, true
	result := make(chan *ui.Bitmap, 1)
	v.loading = result
	svc := c.Services()
	go func() {
		result <- previewBitmap(path, viewerMaxSide)
		svc.Invalidate()
	}()
}

func (v *imageViewer) close() {
	v.open, v.ref, v.bitmap = false, mediaRef{}, nil
}

func (v *imageViewer) collect() {
	select {
	case bitmap := <-v.loading:
		v.loading = nil
		if v.open {
			v.bitmap = bitmap
		}
	default:
	}
}

func (v *imageViewer) view(c *ui.Context, theme Theme) {
	if !v.open {
		return
	}
	msg := locales.In(c.Locale())
	label := mediaLabel(c.Locale(), v.ref, false)
	width, height := c.Size()
	maxWidth, maxHeight := max(1, width-72), max(1, height-132)
	ui.DialogBase(c, &v.open, func(backdrop, panel ui.Element) {
		backdrop.Background(nrgba(color.NRGBA{A: 155})).Transition(modalBackdropTransition)
		if !v.open {
			return
		}
		panel.Label(msg.ImageViewerTitle()).Width(min(540, maxWidth)+24).Padding(12).Gap(8).Radius(12).
			Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border)).Shadow(0, 8, 32, 0, nrgba(theme.Shadow)).
			Transition(modalPanelTransition)
		w, h := float32(0), float32(0)
		if v.bitmap != nil {
			iw, ih := ui.ImageSize(v.bitmap)
			scale := min(maxWidth/iw, maxHeight/ih, 2)
			w, h = iw*scale, ih*scale
			panel.Width(max(min(240, maxWidth), w) + 24)
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, label).SingleLine().Ellipsis("…").Grow(1).MinWidth(0).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
			quietGlyphAction(c, theme, "×", msg.ImagePreviewClose(), true).AutoFocus().OnClick(v.close)
		})
		if v.bitmap != nil {
			ui.Row(c).FillWidth().Justify(ui.Center).Children(func() {
				ui.Image(c, v.bitmap).Size(w, h).Fit(ui.Contain).Role(ui.RoleImage).Label(label)
			})
		} else if v.loading != nil {
			ui.Text(c, msg.ImagePreviewLoading()).Role(ui.RoleStatus).TextColor(nrgba(theme.TextMuted))
		} else {
			ui.Text(c, msg.ImagePreviewUnavailable()).Role(ui.RoleStatus).TextColor(nrgba(theme.TextMuted))
		}
	})
	if !v.open {
		v.close()
	}
}
