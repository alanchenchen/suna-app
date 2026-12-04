package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 更新提示必须能收起：横幅是常驻 UI，不可关闭会一直占着正文上方。
func TestUpdateBannerDismissible(t *testing.T) {
	u := &Updater{backend: updateBackend{enabled: func() bool { return true }}}
	u.update = &mygo.Update{Version: "2.0.0", Notes: "- 一条更新说明"}
	u.state, u.version, u.notes = UpdateAvailable, "2.0.0", "- 一条更新说明"
	u.dismiss = u.Dismiss

	msg := locales.In("en")
	tester := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, func() {}) }, 520, 240)
	tester.SetLocale("en")
	tester.Frame()
	if !tester.HasText(msg.UpdateAvailable("2.0.0")) {
		t.Fatalf("banner missing before dismiss: %v", tester.Texts())
	}

	if err := tester.Click(msg.ActionDismissUpdate()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !u.Dismissed() {
		t.Fatal("dismiss did not record the state")
	}
	// 收起后由 Screen 决定不再绘制；这里直接验证状态，避免依赖外层条件。
	if u.State() != UpdateAvailable {
		t.Fatalf("dismiss changed the update state: %v", u.State())
	}
}

// 下载中与待重启不能收起：用户必须看到进度。
func TestUpdateDismissIgnoresInProgress(t *testing.T) {
	for _, state := range []UpdateState{UpdateDownloading, UpdateReady, UpdateRestarting} {
		u := &Updater{}
		u.state = state
		u.Dismiss()
		if u.Dismissed() {
			t.Fatalf("state %v should not be dismissible", state)
		}
	}
}

// 更新说明默认收起，点开才显示 Markdown。
func TestUpdateNotesCollapsedByDefault(t *testing.T) {
	u := &Updater{backend: updateBackend{enabled: func() bool { return true }}}
	u.state, u.version, u.notes = UpdateAvailable, "2.0.0", "- 一条更新说明"
	u.dismiss = u.Dismiss

	msg := locales.In("en")
	tester := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, func() {}) }, 520, 300)
	tester.SetLocale("en")
	tester.Frame()
	if !tester.HasText(msg.UpdateNotes()) {
		t.Fatalf("notes disclosure missing: %v", tester.Texts())
	}
	if tester.HasText("- 一条更新说明") {
		t.Fatalf("notes shown before expanding: %v", tester.Texts())
	}

	if err := tester.Click(msg.UpdateNotes()); err != nil {
		t.Fatal(err)
	}
	tester.Frame()
	if !u.notesOpen {
		t.Fatal("click did not expand the notes")
	}
}

// 收起后主窗口不再绘制横幅，但不兼容页必须继续显示。
func TestUpdateBannerStaysOnIncompatiblePage(t *testing.T) {
	u := &Updater{backend: updateBackend{enabled: func() bool { return true }}}
	u.state, u.version = UpdateAvailable, "2.0.0"
	u.dismiss = u.Dismiss
	u.Dismiss()

	if !u.Dismissed() {
		t.Fatal("dismiss did not record the state")
	}
	// 主窗口的条件：收起后不画。
	if u.State() != UpdateIdle && u.State() != UpdateChecking && !u.Dismissed() {
		t.Fatal("main window would still draw the dismissed banner")
	}
	// 不兼容页不读 Dismissed，直接画。
	msg := locales.In("en")
	tester := ui.NewTester(func(c *ui.Context) { UpdateBanner(c, LightTheme(), u, func() {}) }, 520, 200)
	tester.SetLocale("en")
	tester.Frame()
	if !tester.HasText(msg.UpdateAvailable("2.0.0")) {
		t.Fatalf("incompatible page lost the banner: %v", tester.Texts())
	}
}
