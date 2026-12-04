package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 只有图片扩展名被接受，其它文件静默忽略。
func TestImageAttachments(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.png"), "png")
	writeFile(t, filepath.Join(dir, "b.JPG"), "jpg")
	writeFile(t, filepath.Join(dir, "c.pdf"), "pdf")

	attachments := imageAttachments([]string{
		filepath.Join(dir, "a.png"),
		filepath.Join(dir, "b.JPG"),
		filepath.Join(dir, "c.pdf"),
		filepath.Join(dir, "missing.png"),
	})
	if len(attachments) != 2 {
		t.Fatalf("attachments = %d, want 2 (png, JPG)", len(attachments))
	}
	for _, attachment := range attachments {
		if len(attachment.Data) == 0 {
			t.Fatalf("attachment %q has no data", attachment.Name)
		}
		if attachment.Ext == "" {
			t.Fatalf("attachment %q has no ext", attachment.Name)
		}
	}
}

// 扩展名判断必须大小写不敏感。
func TestIsImagePath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/a/b.png", true},
		{"/a/b.PNG", true},
		{"/a/b.jpeg", true},
		{"/a/b.txt", false},
		{"/a/b", false},
		{"", false},
	}
	for _, tt := range tests {
		if got := isImagePath(tt.path); got != tt.want {
			t.Fatalf("isImagePath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

// 能力门控只看 content_sources，不按版本号推断。
func TestSupportsImagePath(t *testing.T) {
	if supportsImagePath(nil) {
		t.Fatal("supportsImagePath(nil) = true, want false")
	}

	without := &protocol.HelloResult{ContentSources: map[string]bool{"text": true}}
	if supportsImagePath(without) {
		t.Fatal("supportsImagePath without image_path = true, want false")
	}

	with := &protocol.HelloResult{ContentSources: map[string]bool{"image_path": true}}
	if !supportsImagePath(with) {
		t.Fatal("supportsImagePath with image_path = false, want true")
	}
}

// 图文消息以图片块开头，使 Runtime 在恢复时标为 media。
func TestMessageParts(t *testing.T) {
	parts := messageParts("看这张图", []attachment{{Path: "/abs/a.png", Name: "a.png"}})
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	if parts[0].Type != "image" || parts[0].Source.Kind != protocol.AttachmentKindPath {
		t.Fatalf("parts[0] = %+v, want local image", parts[0])
	}
	if parts[1].Type != "text" || parts[1].Text != "看这张图" {
		t.Fatalf("parts[1] = %+v, want text", parts[1])
	}
}

// 拖拽的图片引用原路径，粘贴的图片用 attachment：只有后者多一份副本。
func TestMessagePartsSourceKind(t *testing.T) {
	parts := messageParts("", []attachment{
		{Path: "/abs/a.png", Name: "a.png"},
		{Path: "/home/.suna/attachments/s/sha256-x.png", Name: "sha256-x.png", pasted: true},
	})
	if len(parts) != 2 {
		t.Fatalf("parts = %d, want 2", len(parts))
	}
	if parts[0].Source.Kind != protocol.AttachmentKindPath {
		t.Fatalf("dragged image kind = %q, want path", parts[0].Source.Kind)
	}
	if parts[1].Source.Kind != protocol.AttachmentKindAttachment {
		t.Fatalf("pasted image kind = %q, want attachment", parts[1].Source.Kind)
	}
}

// 只有图片没有文字也必须能发送。
func TestMessagePartsImageOnly(t *testing.T) {
	parts := messageParts("", []attachment{{Path: "/abs/a.png", Name: "a.png"}})
	if len(parts) != 1 || parts[0].Type != "image" {
		t.Fatalf("parts = %+v, want one image", parts)
	}
}

// 空输入必须返回空，调用方据此不发消息。
func TestMessagePartsEmpty(t *testing.T) {
	if parts := messageParts("", nil); len(parts) != 0 {
		t.Fatalf("parts = %+v, want empty", parts)
	}
}

// 附件目录必须落在 ~/.suna/attachments/<sessionID>/，
// 这样 Runtime 删会话时会一并清理。
func TestAttachmentsDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	dir, err := attachmentsDir("session-1")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".suna", "attachments", "session-1")
	if dir != want {
		t.Fatalf("attachmentsDir() = %q, want %q", dir, want)
	}
}

// 空或非法 session ID 必须拒绝，避免写到目录之外。
func TestAttachmentsDirRejectsBadID(t *testing.T) {
	for _, id := range []string{"", "  ", ".", "..", "a/b", `a\b`} {
		if _, err := attachmentsDir(id); err == nil {
			t.Fatalf("attachmentsDir(%q) error = nil, want error", id)
		}
	}
}

// 同一内容重复保存必须复用同一文件，不重复占用空间。
func TestSaveImageDedupes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	data := []byte("fake-png-bytes")

	first, err := saveImage("session-1", data, ".png")
	if err != nil {
		t.Fatal(err)
	}
	second, err := saveImage("session-1", data, ".png")
	if err != nil {
		t.Fatal(err)
	}
	if first != second {
		t.Fatalf("saveImage() paths differ: %q vs %q", first, second)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatalf("saved file missing: %v", err)
	}
}

// 不同会话的图片必须落在各自目录，互不干扰。
func TestSaveImagePerSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	data := []byte("fake-png-bytes")

	a, err := saveImage("session-a", data, ".png")
	if err != nil {
		t.Fatal(err)
	}
	b, err := saveImage("session-b", data, ".png")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(a) == filepath.Dir(b) {
		t.Fatalf("both saved to %q, want separate session dirs", filepath.Dir(a))
	}
}

// 扩展名规范化：未知类型退回 .png。
func TestNormalizeExt(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{".png", ".png"},
		{"PNG", ".png"},
		{".jpg", ".jpg"},
		{"", ".png"},
		{".txt", ".png"},
	}
	for _, tt := range tests {
		if got := normalizeExt(tt.in); got != tt.want {
			t.Fatalf("normalizeExt(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// MIME 到扩展名映射。
func TestImageExtFromMime(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"image/png", ".png"},
		{"image/jpeg", ".jpg"},
		{"IMAGE/WEBP", ".webp"},
		{"", ".png"},
		{"application/pdf", ".png"},
	}
	for _, tt := range tests {
		if got := imageExtFromMime(tt.in); got != tt.want {
			t.Fatalf("imageExtFromMime(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

// 重复添加同一图片必须去重。
func TestAddImagesDedupes(t *testing.T) {
	c := NewComposer()
	image := attachment{Data: []byte("x"), Name: "a.png", Ext: ".png"}
	c.addImages([]attachment{image, image})
	if len(c.attachments) != 1 {
		t.Fatalf("attachments = %d, want 1", len(c.attachments))
	}
}

// Clear 必须同时清空草稿与附件。
func TestComposerClearResetsAttachments(t *testing.T) {
	c := NewComposer()
	c.draft = "你好"
	c.attachments = []attachment{{Data: []byte("x"), Name: "a.png"}}
	c.Clear()
	if c.draft != "" || len(c.attachments) != 0 {
		t.Fatalf("after Clear: draft=%q attachments=%d, want both empty", c.draft, len(c.attachments))
	}
}

// writeFile 写入测试文件。
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
