package ui

import (
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/egoist/mygo/ui"
)

// 粘贴的图片在快照里只有 attachment:<文件名>，没有绝对路径。
// 切回会话时必须按当前会话拼回附件目录，否则只能显示「预览不可用」。
func TestPastedImagePreviewsAfterSwitchingBack(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	data, err := os.ReadFile(mustPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	const sessionID = "session-pasted"
	name := "sha256-example.png"
	dir := filepath.Join(home, ".suna", "attachments", sessionID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}

	// Runtime 的 attachment 引用：只有名字，没有路径。
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{{
		Role:    "user",
		Content: "看图",
		Parts: []protocol.MessagePart{
			{Type: "image", Source: protocol.AttachmentRef{Kind: "attachment", Name: name, MimeType: "image/png"}},
			{Type: "text", Text: "看图"},
		},
	}}})
	v := NewTimelineView()
	v.sessionID = sessionID
	tester := ui.NewTester(func(c *ui.Context) { v.userRow(c, LightTheme(), tl.Entries()[0]) }, 640, 320)
	tester.SetLocale(LangEnglish)

	// 能预览时会渲染出可点击的图片元素；拼不出路径时只显示不可用文案。
	userImageAccess(t, tester, name)
}

// 别的会话的附件目录不能借当前会话 ID 读到。
func TestPastedImageDoesNotEscapeSessionDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	data, err := os.ReadFile(mustPNG(t))
	if err != nil {
		t.Fatal(err)
	}
	const other, current = "session-other", "session-current"
	name := "sha256-shared.png"
	dir := filepath.Join(home, ".suna", "attachments", other)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}

	summary := "[image: " + name + ", image/png, source=attachment:" + name + "]"
	tl := timeline.New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{{
		Role: "user", Content: summary,
	}}})
	v := NewTimelineView()
	v.sessionID = current
	tester := ui.NewTester(func(c *ui.Context) { v.userRow(c, LightTheme(), tl.Entries()[0]) }, 640, 320)
	tester.SetLocale(LangEnglish)

	if _, ok := tester.AccessByRole(ui.RoleImage, "Image · "+name); ok {
		t.Fatal("previewed an attachment that belongs to another session")
	}
}

// mustPNG 写一张 1×1 PNG 到临时目录，返回路径。
func mustPNG(t *testing.T) string {
	t.Helper()
	path, _ := composerTestPNG(t, "source.png", color.RGBA{R: 180, A: 255})
	return path
}
