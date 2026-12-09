package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

func TestComposerMultilineLayout(t *testing.T) {
	c := NewComposer()
	var sent []string
	theme := LightTheme()
	tester := ui.NewTester(func(ctx *ui.Context) {
		ctx.SetTheme(mygoTheme(theme))
		c.View(ctx, theme, nil, nil, nil, func(text string) { sent = append(sent, text) }, nil, nil, 0)
	}, 400, 360)
	bounds := func() ui.Rect { return composerControl(t, tester, locales.InputPlaceholder()) }
	oneLine := bounds()

	tester.Type("firstXtail")
	for range len("tail") {
		tester.Key(0, ui.KeyLeft)
	}
	tester.Key(ui.Shift, ui.KeyLeft) // select X
	firstCaret, ok := tester.TextCaret()
	if !ok {
		t.Fatal("composer did not get text focus")
	}
	tester.Key(ui.Shift, ui.KeyEnter)
	if c.Draft() != "first\ntail" || len(sent) != 0 {
		t.Fatalf("Shift+Enter: draft=%q, sent=%q", c.Draft(), sent)
	}
	secondCaret, ok := tester.TextCaret()
	if twoLines := bounds(); twoLines.H <= oneLine.H || !ok || secondCaret.Y <= firstCaret.Y {
		t.Fatalf("newline not laid out: one=%+v two=%+v carets=%+v, %+v", oneLine, twoLines, firstCaret, secondCaret)
	}
	button := composerControl(t, tester, locales.ActionSend())
	if button.W != sendSize || button.H != sendSize || button.X < bounds().X+bounds().W {
		t.Fatalf("send button stretched or overlaps the editor: %+v", button)
	}

	// A single paragraph wraps at the actual width available beside Send.
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type(strings.Repeat("word ", 22))
	if wrapped := bounds(); wrapped.H <= oneLine.H || wrapped.W != oneLine.W {
		t.Fatalf("soft wrapping did not grow the editor at a fixed width: one=%+v wrapped=%+v", oneLine, wrapped)
	}

	// The card stops growing at six lines, but the editor still follows the caret.
	tester.Key(ui.Cmd, ui.KeyA)
	tester.SetClipboard("1\n2\n3\n4\n5\n6")
	tester.Key(ui.Cmd, ui.KeyV)
	six := bounds()
	if six.H <= 4*oneLine.H || six.H > 6*oneLine.H+1 {
		t.Fatalf("six lines: editor height=%v, one-line height=%v", six.H, oneLine.H)
	}
	long := strings.Repeat("several lines\n", 20) + "last"
	tester.Key(ui.Cmd, ui.KeyA)
	tester.SetClipboard(long)
	tester.Key(ui.Cmd, ui.KeyV)
	caret, ok := tester.TextCaret()
	if c.Draft() != long || bounds() != six || !ok || caret.Y < six.Y || caret.Y+caret.H > six.Y+six.H+1 {
		t.Fatalf("overflow: draft=%q editor=%+v six=%+v caret=%+v", c.Draft(), bounds(), six, caret)
	}
	if len(sent) != 0 {
		t.Fatalf("pasting sent %q", sent)
	}
	tester.Key(0, ui.KeyEnter)
	if !slices.Equal(sent, []string{long}) || c.Draft() != long {
		t.Fatalf("Enter must send exactly once without clearing the draft: sent=%q draft=%q", sent, c.Draft())
	}
	c.Clear()
	tester.Frame()
	if got := bounds(); got != oneLine {
		t.Fatalf("clear did not restore the single-line layout: got=%+v want=%+v", got, oneLine)
	}
}

func TestComposerFlowIMEAndMultilineSend(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	a, server := connectFake(t)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	before := server.Calls()
	tester.Type("first")
	tester.Key(ui.Shift, ui.KeyEnter)
	tester.Compose("日本語", 3)
	tester.Key(0, ui.KeyEnter)
	tester.Key(ui.Shift, ui.KeyEnter)
	if screen.composer.Draft() != "first\n" || screen.composer.busy() || !slices.Equal(server.Calls(), before) {
		t.Fatalf("editing or IME Enter started a send or changed the draft: %q", screen.composer.Draft())
	}

	tester.Type("日本語") // commit the marked text
	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool { return !screen.composer.busy() && len(server.Messages()) == 1 })
	if got := server.Messages(); !slices.Equal(got, []string{"first\n日本語"}) {
		t.Fatalf("submitted messages = %q", got)
	}
	if screen.composer.Draft() != "" || !tester.Focused(locales.InputPlaceholder()) || len(server.Sessions()) != 1 {
		t.Fatal("successful first send did not clear and refocus the composer in the new session")
	}
}

func TestComposerTextPasteSelectionAndUndo(t *testing.T) {
	c := NewComposer()
	tester := ui.NewTester(func(ctx *ui.Context) {
		c.View(ctx, LightTheme(), nil, nil, nil, nil, nil, nil, 0)
	}, 400, 300)
	tester.Type("[old]")
	tester.Key(0, ui.KeyLeft)
	for range len("old") {
		tester.Key(ui.Shift, ui.KeyLeft)
	}
	tester.SetClipboard("第一行\r\nnext\rlast")
	tester.Key(ui.Cmd, ui.KeyV)
	if c.Draft() != "[第一行\nnext\nlast]" || len(c.Attachments()) != 0 {
		t.Fatalf("text paste did not replace only the selection and preserve newlines: %q", c.Draft())
	}
	tester.Key(ui.Cmd, ui.KeyZ)
	if c.Draft() != "[old]" {
		t.Fatalf("text paste was not one undo step: %q", c.Draft())
	}

	// A broken image representation must not swallow the text alternative.
	tester.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.PNG, []byte("not a PNG")),
		transfer.Bytes(transfer.Text, []byte("fallback")),
	)))
	tester.Command("paste")
	if c.Draft() != "[fallback]" || len(c.Attachments()) != 0 {
		t.Fatalf("invalid image paste: draft=%q attachments=%d", c.Draft(), len(c.Attachments()))
	}
}

func TestComposerFlowClipboardImageSendsOnlyOnEnter(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	a, server := connectFake(t)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	before := server.Calls()
	data := composerClipboardPNG(t)
	name := locales.ClipboardImageName("1", "1")

	// Ordinary paste of image-only data through the real TextArea callback.
	tester.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, data))))
	tester.Key(ui.Cmd, ui.KeyV)
	images := screen.composer.Attachments()
	if len(images) != 1 || images[0].Name != name || images[0].Ext != ".png" || !bytes.Equal(images[0].Data, data) {
		t.Fatalf("clipboard image not staged: %+v", images)
	}
	if !tester.HasText(truncateName(name, 12)) {
		t.Fatal("pasted image chip was not shown")
	}

	// Edit-menu paste uses the same path. A duplicate with a text alternative
	// is still consumed; neither the draft nor the selection should change.
	tester.Type("keep selected")
	tester.Key(ui.Cmd, ui.KeyA)
	tester.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.PNG, data),
		transfer.Bytes(transfer.Text, []byte("image alternative")),
	)))
	tester.Command("paste")
	if screen.composer.Draft() != "keep selected" || len(screen.composer.Attachments()) != 1 {
		t.Fatalf("duplicate image paste edited text or added a chip: draft=%q attachments=%d", screen.composer.Draft(), len(screen.composer.Attachments()))
	}
	tester.Key(0, ui.KeyBackspace)
	if screen.composer.Draft() != "" {
		t.Fatalf("image paste changed the selection: draft=%q", screen.composer.Draft())
	}
	if screen.composer.busy() || a.CurrentSessionID() != "" || !slices.Equal(server.Calls(), before) {
		t.Fatalf("pasting alone ran RPCs: before=%v after=%v", before, server.Calls())
	}
	if _, err := os.Stat(filepath.Join(home, ".suna", "attachments")); !os.IsNotExist(err) {
		t.Fatalf("pasting alone wrote attachments: stat error=%v", err)
	}

	tester.Key(0, ui.KeyEnter)
	waitComposerFlow(t, screen, tester, func() bool { return !screen.composer.busy() && len(server.Messages()) == 1 })
	if got := server.Messages(); !slices.Equal(got, []string{""}) || len(server.Sessions()) != 1 || len(screen.composer.Attachments()) != 0 {
		t.Fatalf("expected one image-only send with one new session, got messages=%q sessions=%v attachments=%d", got, server.Sessions(), len(screen.composer.Attachments()))
	}
	dir, err := attachmentsDir(a.CurrentSessionID())
	if err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil || len(files) != 1 {
		t.Fatalf("saved attachments = %v, err=%v", files, err)
	}
	saved, err := os.ReadFile(filepath.Join(dir, files[0].Name()))
	if err != nil || !bytes.Equal(saved, data) {
		t.Fatalf("saved image does not match clipboard: err=%v", err)
	}
	if calls := server.Calls()[len(before):]; composerCallCount(calls, protocol.MethodAgentSendMessage) != 1 {
		t.Fatalf("Enter sent more than once: %v", calls)
	}
}

func TestComposerPasteScopedToEditableInput(t *testing.T) {
	c := NewComposer()
	var other string
	var decision *decisionView
	tester := ui.NewTester(func(ctx *ui.Context) {
		ui.Column(ctx).Fill().Children(func() {
			ui.TextInput(ctx, &other).Label("Other field")
			c.View(ctx, LightTheme(), nil, nil, decision, nil, nil, nil, 0)
		})
	}, 400, 300)
	tester.Type("preserved draft")
	tester.SetClipboardData(transfer.New(transfer.NewItem(
		transfer.Bytes(transfer.PNG, composerClipboardPNG(t)),
		transfer.Bytes(transfer.Text, []byte("other field text")),
	)))
	if err := tester.Click("Other field"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Cmd, ui.KeyV)
	if other != "other field text" || len(c.Attachments()) != 0 {
		t.Fatalf("composer intercepted paste into another field: other=%q attachments=%d", other, len(c.Attachments()))
	}
	// Guard 形态不允许输入。
	decision = &decisionView{form: decisionApprove, draw: func() {}, actions: func() {}}
	tester.Frame()
	// Guard 形态不给输入框：草稿原样保留，也没有可粘贴的目标。
	if tester.HasText(locales.InputPlaceholder()) {
		t.Fatalf("blocked composer still shows an input: %q", tester.Texts())
	}
	if c.Draft() != "preserved draft" || len(c.Attachments()) != 0 {
		t.Fatalf("blocked composer lost its draft: %q, attachments=%d", c.Draft(), len(c.Attachments()))
	}
}

func composerClipboardPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.SetRGBA(0, 0, color.RGBA{G: 160, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}
