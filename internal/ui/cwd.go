package ui

import (
	"os"
	"path/filepath"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// pickDirectory 打开系统文件夹选择器，返回选中的绝对路径。
//
// 取消或失败返回空字符串：调用方据此保持原值。
// 只在用户主动点击时调用，不做隐式弹窗。
func pickDirectory(title, defaultPath string) string {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       title,
		DefaultPath: defaultPath,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return ""
	}
	return paths[0]
}

// 用户目录是唯一无假设的选择：不需要用户理解 cwd，也不越界到
// 其它项目。用户想换时通过文件夹选择器显式指定。
func defaultCWD() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return "."
	}
	return home
}

// currentFolder 展示 Runtime 确认的会话目录，点开可复制路径或在系统里打开。
//
// 不提供修改：会话的 cwd 在创建时固定，改它等于换一个会话。
func (s *Screen) currentFolder(c *ui.Context, theme Theme) {
	store := s.app.Sessions()
	if store == nil {
		return
	}
	snapshot := store.Current()
	if snapshot == nil || snapshot.CWD == "" {
		return
	}
	path := snapshot.CWD
	label := displayCWD(path)
	if label != "~" && label != "." {
		label = filepath.Base(filepath.Clean(path))
	}
	msg := locales.In(c.Locale())
	// 胶囊形状：比裸文字更像可点的控件，但不抢标题栏的注意力。
	chip := ui.ButtonBase(c).MaxWidthPercent(44).Shrink(1).MinWidth(0).Gap(6).
		Padding(3, 8).Radius(7).AlignItems(ui.Center).Transition(hoverColorTransition).
		Role(ui.RoleMenuButton).Label(msg.CwdLabel()).Tooltip(path).
		Cursor(ui.CursorPointer)
	chip.Children(func() {
		ui.Icon(c, windowFolderIcon).Role(ui.RoleNone).Size(14, 14).Shrink(0).TextColor(nrgba(theme.TextMuted))
		ui.Text(c, label).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).
			FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
	})
	chip.PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(msg.ActionOpenInFinder()).Chosen() {
			if err := openPath(path); err != nil {
				s.showToast(err.Error())
			}
		}
		if m.Item(msg.ActionCopyPath()).Chosen() {
			c.WriteClipboard(path)
			s.showToast(msg.ActionCopiedPath())
		}
	})
}

// displayCWD 把路径缩成适合展示的短形式（~/ 代替用户目录）。
func displayCWD(path string) string {
	if path == "" {
		return locales.CwdDefault()
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return path
	}
	if path == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, path); err == nil && !filepath.IsAbs(rel) &&
		rel != ".." && len(rel) > 0 && rel[0] != '.' {
		return "~/" + rel
	}
	return path
}
