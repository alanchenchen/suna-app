package ui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestChatReplyCopyAccessibleAndExact(t *testing.T) {
	v := NewTimelineView()
	entry := &timeline.Entry{ID: "a", Kind: timeline.KindAssistant, Text: "# Heading\n\n**Exact** reply"}
	tt := myui.NewTester(func(c *myui.Context) { v.assistantRow(c, LightTheme(), entry, nil) }, 450, 240)
	label := locales.CopyReply()
	button, ok := tt.AccessByRole(myui.RoleButton, label)
	if !ok || !button.Focusable || button.Disabled {
		t.Fatalf("copy button is not accessible: %+v, found %v", button, ok)
	}
	r, ok := tt.Find(label)
	if !ok {
		t.Fatal("copy button missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	if tt.Cursor() != myui.CursorPointer {
		t.Fatal("the copy action has no hand cursor")
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	if copied := tt.Clipboard(); copied != entry.Text {
		t.Fatalf("copied %q, want raw reply %q", copied, entry.Text)
	}
	if !tt.HasText(locales.ReplyCopied()) {
		t.Fatalf("no copy feedback in %q", tt.Texts())
	}
	tt.Advance(3 * time.Second)
	if tt.HasText(locales.ReplyCopied()) {
		t.Fatal("copy feedback did not disappear")
	}
	tt.FailClipboard(errors.New("clipboard unavailable"))
	tt.SetClipboard("previous clipboard contents")
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText(locales.ReplyCopyFailed()) || tt.HasText(locales.ReplyCopied()) || tt.Clipboard() != "previous clipboard contents" {
		t.Fatalf("failed write did not preserve clipboard and show failure: %q", tt.Texts())
	}
	entry.Streaming = true
	tt.Frame()
	if _, ok := tt.AccessByRole(myui.RoleButton, label); ok {
		t.Fatal("streaming reply offered copy")
	}
}

func TestStreamingReplyShowsCurrentTextWithoutExtraPacing(t *testing.T) {
	v := NewTimelineView()
	entry := &timeline.Entry{ID: "a", Kind: timeline.KindAssistant, Text: "First partial reply", Streaming: true}
	tt := myui.NewTester(func(c *myui.Context) { v.assistantRow(c, LightTheme(), entry, nil) }, 450, 240)
	if !tt.HasText(entry.Text) {
		t.Fatalf("first delta hidden: %q", tt.Texts())
	}
	entry.Text += " before the tool"
	tt.Frame()
	if !tt.HasText(entry.Text) {
		t.Fatalf("appended delta hidden: %q", tt.Texts())
	}
}

func TestUserMessageSelectableWithoutEditing(t *testing.T) {
	v := NewTimelineView()
	entry := &timeline.Entry{ID: "u", Kind: timeline.KindUser, Text: "Order 12345 shipped"}
	tt := myui.NewTester(func(c *myui.Context) { v.userRow(c, LightTheme(), entry) }, 450, 240)
	r, ok := tt.Find(entry.Text)
	if !ok {
		t.Fatal("user text missing")
	}
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	if tt.Cursor() != myui.CursorText {
		t.Fatal("selectable text does not have a text cursor")
	}
	y := r.Y + r.H/2
	x := r.X + r.W/5
	end := r.X + r.W*3/5
	tt.Press(x, y)
	tt.Move(end, y)
	tt.Release(end, y)
	tt.Key(myui.Cmd, myui.KeyC)
	if got := tt.Clipboard(); got == "" || got == entry.Text || !strings.Contains(entry.Text, got) {
		t.Fatalf("drag did not select a substring: %q", got)
	}
	tt.Key(myui.Cmd, myui.KeyA)
	tt.Key(myui.Cmd, myui.KeyC)
	if got := tt.Clipboard(); got != entry.Text {
		t.Fatalf("selection copied %q", got)
	}
	tt.Type("changed")
	if entry.Text != "Order 12345 shipped" {
		t.Fatalf("user message changed: %q", entry.Text)
	}
}

func TestDurationNeverInventsCompletedEnd(t *testing.T) {
	msg := locales.In("en")
	start := time.Now().Add(-time.Minute)
	if got := roundDuration(msg, start, time.Time{}, false); got != "" {
		t.Fatalf("invented completed duration %q", got)
	}
	if got := roundDuration(msg, start, start.Add(500*time.Millisecond), false); got != "500ms" {
		t.Fatalf("duration = %q", got)
	}
	if got := roundDuration(msg, start, start.Add(-time.Second), false); got != "" {
		t.Fatalf("negative duration = %q", got)
	}
}
