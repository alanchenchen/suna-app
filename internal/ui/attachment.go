package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 支持的图片扩展名。
//
// 只做扩展名筛选，不做文件内容校验：真正的校验在 Runtime 的
// media.ValidateImage 里（存在、常规文件、非符号链接、MIME）。
// App 重复实现会导致两边判断不一致。
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true,
	".webp": true, ".bmp": true, ".heic": true, ".heif": true,
}

// attachment 是输入区里一张待发送的图片。
//
// 两种来源统一成一种结构：
//   - 拖拽：已读入内存，发送时写入会话附件目录；
//   - 粘贴：已在内存里，同上。
//
// 之所以都先读进内存而不是直接引用原路径：拖拽的文件可能在发送前
// 被移动或删除，读进内存能保证发送时内容仍然有效。
type attachment struct {
	// Data 是图片原始字节。
	Data []byte
	// Name 是展示名。
	Name string
	// Ext 是扩展名（含点）。
	Ext string
	// 缩略图只在进入草稿时解码，与原图一起随草稿释放。
	thumbnail *ui.Bitmap
}

// imageAttachments 把拖入的文件路径读成附件。
//
// 非图片文件被忽略而不是报错：用户拖一个文件夹或文档过来时，
// 静默跳过比弹错误更符合直觉。读取失败的文件同样跳过。
func imageAttachments(paths []string) []attachment {
	out := make([]attachment, 0, len(paths))
	for _, path := range paths {
		if !isImagePath(path) {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		out = append(out, attachment{
			Data: data,
			Name: filepath.Base(path),
			Ext:  filepath.Ext(path),
		})
	}
	return out
}

// isImagePath 判断路径是否为支持的图片。
func isImagePath(path string) bool {
	return imageExtensions[strings.ToLower(filepath.Ext(path))]
}

// supportsImagePath 报告 Runtime 是否支持本地图片路径。
//
// 能力门控只看 runtime.hello 的 content_sources，不按版本号推断。
func supportsImagePath(hello *protocol.HelloResult) bool {
	if hello == nil {
		return false
	}
	return hello.ContentSources["image_path"]
}

// messageParts 把草稿与已落盘的图片路径组装成 message parts。
//
// 图片在前、文字在后：Runtime 的 attach 投影只把开头是图片引用的消息
// 标为 media。保留这个顺序，重开会话时不用在普通正文中猜附件边界。
func messageParts(text string, imagePaths []string) []protocol.MessagePart {
	parts := make([]protocol.MessagePart, 0, 1+len(imagePaths))
	for _, path := range imagePaths {
		parts = append(parts, protocol.MessagePart{
			Type: "image",
			Source: protocol.AttachmentRef{
				Kind: protocol.AttachmentKindPath,
				Path: path,
				Name: filepath.Base(path),
			},
		})
	}
	if text != "" {
		parts = append(parts, protocol.MessagePart{Type: "text", Text: text})
	}
	return parts
}
