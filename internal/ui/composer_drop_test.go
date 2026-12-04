package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 拖拽悬停时输入框换成提示，明确只接受图片；松手后恢复。
func TestComposerShowsDropHint(t *testing.T) {
	a, server := connectFake(t)
	prepareComposerChat(t, a, server)
	screen := NewScreen(a, LightTheme())
	tester := ui.NewTester(screen.View, 720, 860)
	tester.SetLocale("en")
	tester.Frame()

	hint := locales.In("en").DragHint()
	if tester.HasText(hint) {
		t.Fatal("drop hint shown without a drag")
	}

	// 悬停但不松手。
	button := composerControl(t, tester, locales.In("en").ActionSend())
	tester.DragFiles(button.X-12, button.Y+button.H/2)
	tester.Frame()
	if !tester.HasText(hint) {
		t.Fatalf("drop hint missing while dragging: %v", tester.Texts())
	}
	// 输入框在拖拽时让位，避免两个焦点抢空间。
	if tester.HasText(locales.In("en").InputPlaceholder()) {
		t.Fatalf("input stayed visible under the drop hint: %v", tester.Texts())
	}
}
