package ui

import (
	"path/filepath"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 摘要解析必须严格：只接受单行、source 唯一、无尾随正文。
func TestParseMediaReference(t *testing.T) {
	local := filepath.Join(t.TempDir(), "b.jpg")
	tests := []struct {
		name       string
		line       string
		wantOK     bool
		wantName   string
		wantSize   string
		wantSource string
	}{
		{
			name:       "full form",
			line:       "[image: a.png, image/png, 12.3KB, source=/abs/a.png]",
			wantOK:     true,
			wantName:   "a.png",
			wantSize:   "12.3KB",
			wantSource: "/abs/a.png",
		},
		{
			name:       "legacy prefix",
			line:       "[uploaded image: b.jpg, source=" + local + "]",
			wantOK:     true,
			wantName:   "b.jpg",
			wantSource: local,
		},
		{
			name:       "url source",
			line:       "[image: c.png, source=https://example.com/c.png]",
			wantOK:     true,
			wantName:   "c.png",
			wantSource: "https://example.com/c.png",
		},
		{
			name:   "plain text",
			line:   "你好，这是普通文本",
			wantOK: false,
		},
		{
			name:   "missing source",
			line:   "[image: a.png, image/png]",
			wantOK: false,
		},
		{
			name:   "trailing text after bracket",
			line:   "[image: a.png, source=/abs/a.png] 后面还有正文",
			wantOK: false,
		},
		{
			name:   "source containing bracket",
			line:   "[image: a.png, source=/abs/a].png]",
			wantOK: false,
		},
		{
			name:   "duplicate source",
			line:   "[image: a.png, source=/a, source=/b]",
			wantOK: false,
		},
		{
			name:       "comma in the name",
			line:       "[image: flowers, spring.png, image/png, 9B, source=attachment:flowers, spring.png]",
			wantOK:     true,
			wantName:   "flowers, spring.png",
			wantSize:   "9B",
			wantSource: "attachment:flowers, spring.png",
		},
		{name: "unsupported source word", line: "[image: ordinary text, source=example]"},
		{name: "empty name", line: "[image: , source=https://example.com/a.png]"},
		{name: "empty source", line: "[image: a.png, image/png, source=]"},
		{name: "multiple lines", line: "[image: a.png,\nimage/png, source=attachment:a.png]"},
		{name: "empty"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ref, ok := parseMediaReference(tt.line)
			if ok != tt.wantOK {
				t.Fatalf("ok = %v, want %v (line %q)", ok, tt.wantOK, tt.line)
			}
			if !ok {
				return
			}
			if ref.Name != tt.wantName {
				t.Fatalf("Name = %q, want %q", ref.Name, tt.wantName)
			}
			if ref.Size != tt.wantSize {
				t.Fatalf("Size = %q, want %q", ref.Size, tt.wantSize)
			}
			if ref.Source != tt.wantSource {
				t.Fatalf("Source = %q, want %q", ref.Source, tt.wantSource)
			}
		})
	}
}

// 只拆开头的连续图片引用，正文保持原样。
// 本地路径可直接预览；attachment: 名只能拼到当前会话的附件目录。
func TestPreviewablePath(t *testing.T) {
	local := filepath.Join(t.TempDir(), "a.png")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	session := "session-1"
	attachment := filepath.Join(home, ".suna", "attachments", session, "sha256-a.png")
	tests := []struct {
		source string
		want   string
	}{
		{local, local},
		{local + ":stream", ""},
		{local + "\n", ""},
		{`\\server\share\a.png`, ""},
		{`\\?\C:\device.png`, ""},
		{"//server/share/a.png", ""},
		// 裸文件名可拼回当前会话的附件目录。
		{"attachment:sha256-a.png", attachment},
		// 带路径分隔符、上级目录或控制字符的名字不能当路径用。
		{"attachment:../a.png", ""},
		{"attachment:sub/a.png", ""},
		{"attachment:", ""},
		{"attachment:.", ""},
		{"attachment:..", ""},
		{"https://example.com/a.png", ""},
		{"relative/a.png", ""},
		{"", ""},
	}
	for _, tt := range tests {
		if got := previewablePath(session, mediaRef{Source: tt.source}); got != tt.want {
			t.Fatalf("previewablePath(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
}

// 没有会话 ID 时不能拼附件路径：不能猜默认目录。
func TestPreviewableAttachmentNeedsSession(t *testing.T) {
	if got := previewablePath("", mediaRef{Source: "attachment:sha256-a.png"}); got != "" {
		t.Fatalf("previewablePath without session = %q, want empty", got)
	}
}

// 体积字段识别必须严格，避免把名称误判成体积。
func TestIsMediaSize(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"12.3KB", true},
		{"1.2MB", true},
		{"512B", true},
		{"8B", true},
		{"12.KB", false},
		{".1MB", false},
		{"1.2.3MB", false},
		{"a.png", false},
		{"image/png", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isMediaSize(tt.in); got != tt.want {
			t.Fatalf("isMediaSize(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}

// 实时消息只接受两种本地来源：拖拽的 path 与粘贴的 attachment。
// 其他来源（URL、空）不把 Path 字段当作可读授权。
func TestLiveMediaAcceptsLocalSourceKinds(t *testing.T) {
	local := filepath.Join(t.TempDir(), "a.png")
	// URL 与空来源不读 Path。
	for _, kind := range []string{"", protocol.AttachmentKindURL} {
		ref := mediaFromPart(protocol.AttachmentRef{Kind: kind, Path: local, Name: "a.png", Size: 1024})
		if ref.Source != "" || ref.Name != "a.png" || ref.Size != "1.0KB" {
			t.Fatalf("source kind %q: %+v", kind, ref)
		}
	}
	// 拖拽的 path 指向原文件，能直接预览。
	ref := mediaFromPart(protocol.AttachmentRef{Kind: protocol.AttachmentKindPath, Path: local})
	if previewablePath("", ref) != local || ref.Name != "a.png" {
		t.Fatalf("path ref: %+v", ref)
	}
	// 粘贴的 attachment 只有名字，按会话附件目录拼回。
	attached := mediaFromPart(protocol.AttachmentRef{Kind: protocol.AttachmentKindAttachment, Name: "a.png"})
	if attached.Source != "attachment:a.png" || attached.Name != "a.png" {
		t.Fatalf("attachment ref: %+v", attached)
	}
}

// MIME 字段识别必须严格。
func TestIsImageMime(t *testing.T) {
	tests := []struct {
		in   string
		want bool
	}{
		{"image/png", true},
		{"image/jpeg", true},
		{"text/plain", false},
		{"image/", false},
		{"a.png", false},
	}
	for _, tt := range tests {
		if got := isImageMime(tt.in); got != tt.want {
			t.Fatalf("isImageMime(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
