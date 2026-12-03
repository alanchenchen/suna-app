package ui

import (
	"image/png"
	"os"
	"strings"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/egoist/mygo/ui"
)

// 官网素材由 App 自己渲染，保证导览图所见即所得。
// 首屏演示是手写 DOM（见 website/），不依赖这些图。
//
// 语言来自 MYGO_LOCALE（视图读全局 locale），所以分两次生成：
//
//	MYGO_LOCALE=en      SNAPSHOT=1 go test -run TestWebsiteAssets ./internal/ui
//	MYGO_LOCALE=zh-Hans SNAPSHOT=1 go test -run TestWebsiteAssets ./internal/ui
func TestWebsiteAssets(t *testing.T) {
	suffix, copy := "en", shotCopyEN
	if shotLocale() == "zh-Hans" {
		suffix, copy = "zh", shotCopyZH
	}

	// 导览图：更矮的窗口，减少大片空白。
	shot(t, "../../website/assets/app-empty-light-"+suffix+".png", NewScreen(readyApp(), LightTheme()).View, 720, 560)
	shot(t, "../../website/assets/app-empty-dark-"+suffix+".png", NewScreen(readyApp(), DarkTheme()).View, 720, 560)

	guard := readyApp()
	guard.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1", CWD: "/Users/me/projects/suna", Status: protocol.SessionStatusRunning},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: copy.publish, Kind: protocol.SnapshotKindText},
		},
	})
	guard.Timeline().HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentGuardConfirm,
		Params: []byte(`{"id":"g1","tool":"exec","params":{"command":"npm publish"},"reason":"` + copy.reason + `","can_reply":true}`),
	})
	shot(t, "../../website/assets/app-guard-light-"+suffix+".png", NewScreen(guard, LightTheme()).View, 720, 560)
	shot(t, "../../website/assets/app-guard-dark-"+suffix+".png", NewScreen(guard, DarkTheme()).View, 720, 560)
}

// shotCopy 是导览图里的对话内容；产品界面文案由 locales 提供，这里只放用户可见的示例。
type shotCopy struct {
	publish, reason string
}

var shotCopyEN = shotCopy{
	publish: "Publish this package to npm.",
	reason:  "Publishing packages is blocked by policy",
}

var shotCopyZH = shotCopy{
	publish: "把这个包发布到 npm。",
	reason:  "策略禁止发布 npm 包",
}

// shot 渲染一张导览图。
func shot(t *testing.T, name string, view func(*ui.Context), w, h int) {
	t.Helper()
	tester := ui.NewTester(view, w, h)
	tester.SetLocale(shotLocale())
	// 多跑几帧：滚动到底需要先测量内容高度（MaxY）。
	for i := 0; i < 4; i++ {
		tester.Frame()
	}
	if os.Getenv("SNAPSHOT") == "" {
		if len(tester.Texts()) == 0 {
			t.Fatal("view rendered no text")
		}
		return
	}
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, tester.Image()); err != nil {
		t.Fatal(err)
	}
}

// shotLocale 是截图语言：与 MYGO_LOCALE 一致，让 Tester 的 c.Locale()
// （输入框占位符等）和全局 locales.X() 不混语言。
func shotLocale() string {
	if strings.HasPrefix(strings.ToLower(os.Getenv("MYGO_LOCALE")), "zh") {
		return "zh-Hans"
	}
	return "en"
}
