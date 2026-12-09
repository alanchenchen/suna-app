package ui

import (
	"fmt"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// mediaRef 是图片的预览信息；Name 和 Size 仅用于展示。
type mediaRef struct {
	Name string
	Size string
	// Source 是历史摘要的来源，或实时 part 明示的本地路径。
	Source string
}

// parseMediaReference 只接受 v0.32.3 TUI 支持的单行引用形状，例如：
//
//	[image: a.png, image/png, 12.3KB, source=/abs/a.png]
//
// 只对快照标记为 media 的正文使用；实时消息使用结构化 part。
func parseMediaReference(line string) (mediaRef, bool) {
	var inner string
	legacy := false
	switch {
	case strings.HasPrefix(line, "[image: "):
		inner = strings.TrimPrefix(line, "[image: ")
	case strings.HasPrefix(line, "[uploaded image: "):
		inner = strings.TrimPrefix(line, "[uploaded image: ")
		legacy = true
	default:
		return mediaRef{}, false
	}
	if !strings.HasSuffix(inner, "]") || strings.ContainsAny(inner, "\r\n") {
		return mediaRef{}, false
	}
	inner = strings.TrimSuffix(inner, "]")

	const marker = ", source="
	sourceIndex := strings.Index(inner, marker)
	if sourceIndex < 0 || sourceIndex != strings.LastIndex(inner, marker) {
		return mediaRef{}, false
	}
	source := strings.TrimSpace(inner[sourceIndex+len(marker):])
	// 未转义的 ] 可能已经闭合引用，之后的正文不能一起吞掉。
	if source == "" || strings.Contains(source, "]") {
		return mediaRef{}, false
	}

	fields := inner[:sourceIndex]
	ref := mediaRef{Source: source}
	if idx := strings.LastIndex(fields, ", "); idx >= 0 && isMediaSize(fields[idx+2:]) {
		ref.Size = fields[idx+2:]
		fields = fields[:idx]
	}
	idx := strings.LastIndex(fields, ", ")
	hasMIME := idx >= 0 && isImageMime(fields[idx+2:])
	if hasMIME {
		fields = fields[:idx]
	}
	// 无 MIME 的引用也可由明确的来源类型识别，任意 source= 文字不够。
	if !hasMIME && !strings.HasPrefix(source, "attachment:") && !strings.HasPrefix(source, "http://") &&
		!strings.HasPrefix(source, "https://") && !filepath.IsAbs(source) && !(legacy && source == "attachment") {
		return mediaRef{}, false
	}
	ref.Name = strings.TrimSpace(fields)
	return ref, ref.Name != ""
}

func isImageMime(field string) bool {
	return strings.HasPrefix(field, "image/") && len(field) > len("image/")
}

// isMediaSize 识别 Runtime 格式化的 B、KB、MB 大小。
func isMediaSize(field string) bool {
	value, ok := strings.CutSuffix(field, "B")
	if !ok {
		return false
	}
	if strings.HasSuffix(value, "K") || strings.HasSuffix(value, "M") {
		value = value[:len(value)-1]
	}
	digits, dot := 0, false
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case r == '.' && !dot && digits > 0:
			dot = true
		default:
			return false
		}
	}
	return digits > 0 && !strings.HasSuffix(value, ".")
}

func mediaFromPart(source protocol.AttachmentRef) mediaRef {
	ref := mediaRef{Name: source.Name}
	switch source.Kind {
	case protocol.AttachmentKindPath:
		// 拖拽的图片指向原文件，Path 是绝对路径。
		ref.Source = source.Path
		if ref.Name == "" && previewablePath("", ref) != "" {
			ref.Name = filepath.Base(source.Path)
		}
	case protocol.AttachmentKindAttachment:
		// 粘贴的图片已落到会话附件目录，协议只给名字，没有路径。
		// 拼回 attachment: 前缀，由 previewablePath 按当前会话解析。
		if ref.Name == "" && source.Path != "" {
			ref.Name = filepath.Base(source.Path)
		}
		if ref.Name != "" {
			ref.Source = "attachment:" + ref.Name
		}
	}
	switch {
	case source.Size >= 1<<20:
		ref.Size = fmt.Sprintf("%.1fMB", float64(source.Size)/(1<<20))
	case source.Size >= 1<<10:
		ref.Size = fmt.Sprintf("%.1fKB", float64(source.Size)/(1<<10))
	case source.Size > 0:
		ref.Size = fmt.Sprintf("%dB", source.Size)
	}
	return ref
}

// previewablePath 返回可读取的本地绝对路径；无法安全定位时返回空。
//
// 两种来源：
//   - 绝对路径：拖拽的图片指向原文件；
//   - attachment:<name>：粘贴的图片已落到会话附件目录，按当前会话拼回。
//     只接受裸文件名，不把名字当成路径，也不按默认目录或 CWD 猜。
func previewablePath(sessionID string, ref mediaRef) string {
	if name, ok := strings.CutPrefix(ref.Source, "attachment:"); ok {
		return attachmentPath(sessionID, name)
	}
	path := ref.Source
	if !filepath.IsAbs(path) || strings.ContainsFunc(path, unicode.IsControl) ||
		strings.HasPrefix(strings.ReplaceAll(path, "\\", "/"), "//") ||
		strings.Contains(path[len(filepath.VolumeName(path)):], ":") {
		return ""
	}
	return path
}

// attachmentPath 把附件名拼成会话附件目录下的绝对路径。
//
// 名必须是裸文件名：带分隔符、控制字符或 . / .. 的名字一律拒绝，
// 避免把摘要里的文字当成路径写出目录。
func attachmentPath(sessionID, name string) string {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") ||
		strings.ContainsFunc(name, unicode.IsControl) {
		return ""
	}
	dir, err := attachmentsDir(sessionID)
	if err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

func mediaLabel(locale string, ref mediaRef, unavailable bool) string {
	msg := locales.In(locale)
	label := msg.ImageLabel()
	if unavailable {
		label = msg.ImagePreviewUnavailable()
	}
	if name := strings.TrimSpace(ref.Name); name != "" {
		// 名称不参与文件查找，也不把意外的完整路径或 URL 显示为名称。
		if !strings.ContainsAny(name, "/\\:") && !strings.ContainsFunc(name, unicode.IsControl) {
			label += " · " + name
		}
	}
	if ref.Size != "" {
		label += " · " + ref.Size
	}
	return label
}
