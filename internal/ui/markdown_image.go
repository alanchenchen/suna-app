package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// 回复里的本地图片预览：尺寸与聊天里的附件预览同一档视觉，
// 点击后交给现有的图片查看器放大。
const (
	mdImageMaxWidth  float32 = 480
	mdImageMaxHeight float32 = 360
	mdImageRadius    float32 = 8
	// 解码位图的最长边：列表里不会超过上面的显示尺寸，解码再大只会
	// 占内存。点开放大时查看器会按原文件重新解码。
	mdImageMaxSide = 1200
)

// mdImage 是一张 Markdown 图片的加载状态：后台解码一次后一直复用，
// 直到切会话清空。只由 UI 线程读写。
type mdImage struct {
	bitmap  *ui.Bitmap
	loading <-chan *ui.Bitmap
}

// imageOnlyParagraph 判断段落是否只有图片与空白，与 MyGo 渲染独立
// 图片段落的条件一致；其余段落交回默认渲染。
func imageOnlyParagraph(in []parser.Inline) bool {
	n := 0
	for k := 0; k < len(in); k = in[k].Next {
		switch in[k].Kind {
		case parser.Image:
			n++
		case parser.SoftBreak, parser.LineBreak:
		case parser.Text:
			if strings.TrimSpace(in[k].Text) != "" {
				return false
			}
		default:
			return false
		}
	}
	return n > 0
}

// markdownImageBlock 接管独立成段的图片：默认渲染只能显示成图、不能
// 点击放大，这里换成可点击的图片卡片。
func (v *TimelineView) markdownImageBlock(c *ui.Context, d *parser.Document, i int) bool {
	if d.Block(i).Kind != parser.Paragraph {
		return false
	}
	in := d.Inlines(i)
	if !imageOnlyParagraph(in) {
		return false
	}
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		for k := 0; k < len(in); k = in[k].Next {
			n := &in[k]
			if n.Kind != parser.Image {
				continue
			}
			v.markdownImageCard(c, n, parser.PlainText(in[k+1:n.Next]), msg)
		}
	})
	return true
}

// markdownImageCard 画一张图片卡片；还不能显示时退回 alt 文字。
func (v *TimelineView) markdownImageCard(c *ui.Context, in *parser.Inline, alt string, msg locales.Messages) {
	alt = strings.TrimSpace(alt)
	showAlt := func() {
		label := alt
		if label == "" {
			label = msg.ImageLabel()
		}
		ui.Text(c, label).FontSize(metaFontSize).TextColor(c.Theme().TextMuted)
	}
	if in.Pending || in.Dest == "" {
		showAlt()
		return
	}
	path := v.markdownImagePath(in.Dest)
	if path == "" {
		showAlt()
		return
	}
	bitmap, ok := v.markdownBitmap(c, path)
	if !ok {
		showAlt()
		return
	}
	name := alt
	if name == "" {
		name = filepath.Base(path)
	}
	label := mediaLabel(c.Locale(), mediaRef{Name: name}, false)
	openLabel := msg.ImagePreviewOpen(label)
	w, h := ui.ImageSize(bitmap)
	scale := min(mdImageMaxWidth/w, mdImageMaxHeight/h, 1)
	drawW, drawH := w*scale, h*scale
	frame := ui.Column(c).AlignSelf(ui.Start).Size(drawW, drawH).Radius(mdImageRadius).
		Border(1, c.Theme().Border)
	frame.Role(ui.RoleButton).Label(openLabel).Focusable().Cursor(ui.CursorPointer).Tooltip(openLabel).
		OnClick(func() {
			v.viewer.show(c, mediaRef{Name: filepath.Base(path), Source: path}, v.sessionID)
		})
	frame.Children(func() {
		ui.Image(c, bitmap).Size(drawW, drawH).Fit(ui.Contain).Radius(mdImageRadius).
			Role(ui.RoleImage).Label(label)
	})
}

// markdownImagePath 按会话工作目录解析图片目标：只接受本机文件，
// 不下载远程图片；路径规则与 Markdown 链接一致。
func (v *TimelineView) markdownImagePath(dest string) string {
	cwd := ""
	if v.cwd != nil {
		cwd = v.cwd()
	}
	link := resolveMDLink(dest, cwd)
	if link.path == "" || link.external != "" {
		return ""
	}
	return link.path
}

// markdownBitmap 返回已解码的位图；第一次遇到时在后台解码，完成后
// 请求一帧。解码结果与失败都缓存到切会话。
func (v *TimelineView) markdownBitmap(c *ui.Context, path string) (*ui.Bitmap, bool) {
	if v.images == nil {
		v.images = map[string]*mdImage{}
	}
	e := v.images[path]
	if e == nil {
		e = &mdImage{}
		v.images[path] = e
		ch := make(chan *ui.Bitmap, 1)
		e.loading = ch
		svc := c.Services()
		go func() {
			ch <- loadMarkdownBitmap(path)
			svc.Invalidate()
		}()
	}
	if e.bitmap == nil && e.loading != nil {
		select {
		case bm := <-e.loading:
			e.loading = nil
			e.bitmap = bm
		default:
		}
	}
	return e.bitmap, e.bitmap != nil
}

// loadMarkdownBitmap 读取并缩放本机图片；限制与聊天附件预览一致。
func loadMarkdownBitmap(path string) *ui.Bitmap {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > previewMaxBytes {
		return nil
	}
	return decodePreview(path, info, mdImageMaxSide)
}
