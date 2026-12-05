package ui

import (
	"context"
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func TestLiveUserImagesRenderOnSendAndNotification(t *testing.T) {
	local, _ := composerTestPNG(t, "sent.png", color.RGBA{R: 200, A: 255})
	incoming, _ := composerTestPNG(t, "incoming.png", color.RGBA{B: 200, A: 255})
	for _, mixed := range []bool{false, true} {
		t.Run(fmt.Sprint("mixed=", mixed), func(t *testing.T) {
			a, server := connectFake(t)
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := a.StartChat(ctx, t.TempDir()); err != nil {
				t.Fatal(err)
			}
			var text string
			if mixed {
				text = "Look at the first picture"
			}
			if err := a.SendChatMessage(ctx, a.CurrentSessionID(), "", "local", messageParts(text, []attachment{{Path: local, Name: filepath.Base(local)}})); err != nil {
				t.Fatal(err)
			}
			tester := ui.NewTester(NewScreen(a, LightTheme()).View, 720, 860)
			tester.SetLocale(LangEnglish)
			sent := userImageAccess(t, tester, "sent.png")
			if mixed {
				caption, ok := tester.Find(text)
				if !ok || caption.Y <= sent.Bounds.Y {
					t.Fatalf("sent text not after the preview: %v, %v", caption, sent.Bounds)
				}
			}

			parts := []protocol.MessagePart{{Type: "image", Source: protocol.AttachmentRef{Kind: protocol.AttachmentKindPath, Path: incoming}}}
			if mixed {
				parts = append([]protocol.MessagePart{{Type: "text", Text: "Incoming caption before"}}, parts...)
				parts = append(parts, protocol.MessagePart{Type: "text", Text: "Incoming caption after"})
			}
			pushComposerEvent(t, a, server, protocol.NotifySessionUserMessage, protocol.UserMessageParams{
				SessionID: a.CurrentSessionID(), MessageID: "received", Parts: parts,
			})
			tester.Frame()
			received := userImageAccess(t, tester, "incoming.png")
			if mixed {
				before, hasBefore := tester.Find("Incoming caption before")
				after, hasAfter := tester.Find("Incoming caption after")
				if !hasBefore || !hasAfter || !(before.Y < received.Bounds.Y && received.Bounds.Y < after.Y) {
					t.Fatalf("received image order lost: before=%v image=%v after=%v", before, received.Bounds, after)
				}
				x, y := after.X+after.W/2, after.Y+after.H/2
				tester.Move(x, y)
				if tester.Cursor() != ui.CursorText {
					t.Fatal("incoming caption is not selectable")
				}
				tester.ClickAt(x, y)
				tester.Key(ui.Cmd, ui.KeyA)
				tester.Key(ui.Cmd, ui.KeyC)
				if got := tester.Clipboard(); got != "Incoming caption after" {
					t.Fatalf("copy of selected caption = %q", got)
				}
			}
		})
	}
}

func TestMixedUserImageRendersAfterSwitchingAwayAndBack(t *testing.T) {
	a, server := connectFake(t)
	path, _ := composerTestPNG(t, "retained.png", color.RGBA{R: 200, A: 255})
	const caption = "Caption from the original message"
	if err := a.StartChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	id := a.CurrentSessionID()
	if err := a.SendChatMessage(t.Context(), id, "", "sent", messageParts(caption, []attachment{{Path: path, Name: filepath.Base(path)}})); err != nil {
		t.Fatal(err)
	}
	// 模拟公开 attach 投影：图片引用开头的有序输入恢复为 media。
	server.SetHistory(id, []map[string]any{{"role": "user", "kind": protocol.SnapshotKindMedia,
		"content": "[image: retained.png, image/png, source=" + path + "]\n" + caption}})
	if err := a.NewChat(t.Context(), t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := a.SwitchChat(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	entries := a.Timeline().Entries()
	if len(entries) != 1 || len(entries[0].UserParts) != 0 {
		t.Fatal("expected to render only the restored snapshot")
	}
	tester := ui.NewTester(NewScreen(a, LightTheme()).View, 640, 620)
	tester.SetLocale(LangEnglish)
	image := userImageAccess(t, tester, "retained.png")
	if text, ok := tester.Find(caption); !ok || text.Y <= image.Bounds.Y {
		t.Fatalf("missing or misplaced caption: %v, image %v", text, image.Bounds)
	}
}

func TestUserSnapshotOnlyPreviewsLeadingStrictMedia(t *testing.T) {
	path, _ := composerTestPNG(t, "test.png", color.RGBA{R: 200, A: 255})
	ref := func(name string) string { return "[image: " + name + ", image/png, source=" + path + "]" }
	body := "caption\n" + ref("literal.png")
	for _, tc := range []struct {
		name    string
		kind    protocol.SnapshotMessageKind
		content string
		literal string
		preview bool
	}{
		{name: "text-first projection", kind: protocol.SnapshotKindText, content: body, literal: body},
		{name: "plain reference-shaped text", kind: protocol.SnapshotKindText, content: ref("literal.png"), literal: ref("literal.png")},
		{name: "kind omitted", content: ref("literal.png"), literal: ref("literal.png")},
		{name: "media with text suffix", kind: protocol.SnapshotKindMedia, content: ref("test.png") + "\n" + body, literal: body, preview: true},
		{name: "media with malformed first line", kind: protocol.SnapshotKindMedia, content: ref("literal.png") + " suffix", literal: ref("literal.png") + " suffix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tl := timeline.New()
			tl.RestoreSnapshot(&protocol.SessionSnapshot{Messages: []protocol.SnapshotMessage{{Role: "user", Content: tc.content, Kind: tc.kind}}})
			v := NewTimelineView()
			tester := ui.NewTester(func(c *ui.Context) { v.userRow(c, LightTheme(), tl.Entries()[0]) }, 640, 320)
			tester.SetLocale(LangEnglish)
			text, ok := tester.Find(tc.literal)
			if !ok {
				t.Fatalf("body not rendered verbatim: %q", tester.Texts())
			}
			if tc.preview {
				preview := userImageAccess(t, tester, "test.png")
				if preview.Bounds.Y >= text.Y {
					t.Fatalf("leading media preview must precede the body: image=%v text=%v", preview.Bounds, text)
				}
			} else if _, ok := tester.AccessByRole(ui.RoleImage, "Image · literal.png"); ok {
				t.Fatal("interpreted literal user text as a file reference")
			}
		})
	}
}

func TestUserImagePreviewUnavailable(t *testing.T) {
	local, _ := composerTestPNG(t, "outside.png", color.RGBA{R: 200, A: 255})
	dir := t.TempDir()
	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(local, link); err != nil {
		t.Logf("Skipping symlink case: %v", err)
		link = ""
	}
	invalid := filepath.Join(dir, "invalid.png")
	if err := os.WriteFile(invalid, []byte("not an image"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		ref  mediaRef
	}{
		{"empty", mediaRef{}},
		{"missing", mediaRef{Source: filepath.Join(dir, "absent.png"), Name: "missing.png"}},
		{"not regular", mediaRef{Source: dir, Name: "dir.png"}},
		{"not an image", mediaRef{Source: invalid, Name: "invalid.png"}},
		{"symlink", mediaRef{Source: link, Name: "link.png"}},
		{"remote", mediaRef{Source: "https://example.com/remote.png", Name: "remote.png"}},
		// 没有会话 ID 时不能把 attachment: 名拼成路径，只能显示不可用。
		{"named attachment without session", mediaRef{Source: "attachment:outside.png", Name: "outside.png"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tester := ui.NewTester(func(c *ui.Context) { renderImageAttachment(c, LightTheme(), tc.ref, nil, "") }, 640, 320)
			tester.SetLocale(LangEnglish)
			want := "Image preview unavailable"
			if tc.ref.Name != "" {
				want += " · " + tc.ref.Name
			}
			if !tester.HasText(want) {
				t.Fatalf("missing %q in %q", want, tester.Texts())
			}
		})
	}
}

func userImageAccess(t *testing.T, tester *ui.Tester, name string) ui.AccessInfo {
	t.Helper()
	preview, ok := tester.AccessByRole(ui.RoleButton, locales.In("en").ImagePreviewOpen("Image · "+name))
	if !ok || preview.Bounds.W <= 0 || preview.Bounds.H <= 0 {
		t.Fatalf("missing image preview %q: %v; text=%q", name, preview, tester.Texts())
	}
	return preview
}
