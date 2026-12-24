package ui

import (
	"crypto/sha256"
	hexenc "encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 支持的图片扩展名。
//
// 与 Runtime 的 media 白名单一致（png/jpeg/webp/gif）：多写一种只会让
// 用户以为能发，实际在 Runtime 入口被静默丢掉。
// 只做扩展名筛选，不做内容校验：真正的校验在 Runtime 的 media.ValidateImage。
var imageExtensions = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".gif": true, ".webp": true,
}

// attachment 是输入区里一张待发送的图片。
//
// 两种来源用同一个结构，但发送时的引用方式不同：
//   - 拖拽：引用原文件（Kind=path），不复制；
//   - 粘贴：剪贴板没有文件，先落盘到会话附件目录（Kind=attachment）。
//
// 两种来源都读一份字节进内存：缩略图要解码，且发送前要确认内容仍然可读。
type attachment struct {
	// Data 是图片原始字节，只用于缩略图与发送前校验。
	Data []byte
	// Name 是展示名。
	Name string
	// Ext 是扩展名（含点）。
	Ext string
	// Path 是发送时的引用位置：拖拽为原文件路径，粘贴为落盘后的附件路径。
	Path string
	// pasted 标记来源是剪贴板：只有它需要落盘。
	// 不能只看 Path 是否为空：粘贴的图片落盘后 Path 也非空。
	pasted bool
	// 缩略图只在进入草稿时解码，与原图一起随草稿释放。
	thumbnail *ui.Bitmap
	// key 是附件在草稿里的稳定身份，供进出场过渡识别同一张图。
	key string
}

// attachmentKey 是附件的稳定身份：内容哈希，供进出场过渡识别同一张图，
// 删除其中一张时其余 chip 不会因下标变化被当成新元素。
func attachmentKey(data []byte) string {
	sum := sha256.Sum256(data)
	return hexenc.EncodeToString(sum[:8])
}

// fromFile 报告附件是否引用原文件而不是落盘。
func (a attachment) fromFile() bool { return !a.pasted && a.Path != "" }

// needsImagePath 报告这组附件里是否有需要 image_path 能力的。
//
// 只有拖拽的图片引用原路径；粘贴的图片落到附件目录，走 attachment 引用。
func needsImagePath(images []attachment) bool {
	for _, image := range images {
		if image.fromFile() {
			return true
		}
	}
	return false
}

// needsImageAttachment 报告这组附件里是否有需要 image_attachment 能力的。
func needsImageAttachment(images []attachment) bool {
	for _, image := range images {
		if image.pasted {
			return true
		}
	}
	return false
}

// supportsImageAttachment 报告 Runtime 是否接受会话附件目录内的图片。
func supportsImageAttachment(hello *protocol.HelloResult) bool {
	return hello != nil && hello.ContentSources["image_attachment"]
}

// imageOverLimit 返回第一张超过 Runtime 限制的图片名；未声明上限时不拦截。
func imageOverLimit(hello *protocol.HelloResult, images []attachment) (string, bool) {
	if hello == nil || hello.Limits.MaxImageBytes == nil {
		return "", false
	}
	limit := int64(*hello.Limits.MaxImageBytes)
	for _, image := range images {
		if int64(len(image.Data)) > limit {
			return image.Name, true
		}
	}
	return "", false
}

// imageAttachments 把拖入的文件路径读成附件。
//
// 非图片文件被忽略而不是报错：用户拖一个文件夹或文档过来时，
// 静默跳过比弹错误更符合直觉。读取失败的文件同样跳过。
// 保留原路径：发送时引用它，不复制一份到附件目录。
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
			Path: path,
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

// messageParts 把草稿与图片引用组装成 message parts。
//
// 图片在前、文字在后：Runtime 的 attach 投影只把开头是图片引用的消息
// 标为 media。保留这个顺序，重开会话时不用在普通正文中猜附件边界。
func messageParts(text string, images []attachment) []protocol.MessagePart {
	parts := make([]protocol.MessagePart, 0, 1+len(images))
	for _, image := range images {
		parts = append(parts, protocol.MessagePart{
			Type: "image",
			Source: protocol.AttachmentRef{
				Kind: image.sourceKind(),
				Path: image.Path,
				Name: image.Name,
			},
		})
	}
	if text != "" {
		parts = append(parts, protocol.MessagePart{Type: "text", Text: text})
	}
	return parts
}

// sourceKind 报告发送时的引用类型。
//
// 拖拽的图片还在原处，用 path；粘贴的图片已落到会话附件目录，用 attachment。
// 与 TUI 一致：只有剪贴板图片才多一份副本。
func (a attachment) sourceKind() string {
	if a.pasted {
		return protocol.AttachmentKindAttachment
	}
	return protocol.AttachmentKindPath
}
