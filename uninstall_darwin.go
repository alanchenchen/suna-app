package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	sunaruntime "github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
)

func runInstallerCommand(_ []string) (int, bool) { return 0, false }

func installedMacBundle() (string, os.FileInfo, error) {
	if !mygo.App.IsPackaged() || mygo.App.Name() != "Suna" {
		return "", nil, errors.New("not a packaged Suna App")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", nil, err
	}
	bundle, err := macBundlePath(exe)
	if err != nil {
		return "", nil, err
	}
	info, err := os.Lstat(bundle)
	if err != nil || !info.IsDir() {
		return "", nil, errors.New("not a physical Suna bundle")
	}
	physical, err := filepath.EvalSymlinks(exe)
	if err != nil || physical != exe {
		return "", nil, errors.New("Suna executable path is not physical")
	}
	return bundle, info, nil
}

// macBundlePath 只接受已安装的 Suna.app/Contents/MacOS/Suna。
// Gatekeeper 的 AppTranslocation 临时副本、开发构建与符号链接都不算安装。
func macBundlePath(exe string) (string, error) {
	bin := filepath.Dir(exe)
	contents := filepath.Dir(bin)
	bundle := filepath.Dir(contents)
	if !filepath.IsAbs(bundle) || filepath.Ext(bundle) != ".app" || filepath.Base(bin) != "MacOS" ||
		filepath.Base(contents) != "Contents" || filepath.Base(exe) != "Suna" ||
		strings.Contains(bundle, "/AppTranslocation/") {
		return "", errors.New("not an installed Suna bundle")
	}
	return bundle, nil
}

func cleanMacLogs(home string) error {
	path := filepath.Join(home, "Library", "Logs")
	if !filepath.IsAbs(path) {
		return errors.New("invalid App log path")
	}
	physical, err := filepath.EvalSymlinks(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if physical != path {
		return errors.New("App log path contains a link")
	}
	root, err := os.OpenRoot(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return cleanKnownFilesIn(root, "Suna", func(dir *os.Root) error { return removeKnownFiles(dir, "crash.log") })
}

func showUninstallResult(runtimeErr, filesErr error) {
	if runtimeErr == nil && filesErr == nil {
		return
	}
	text := ""
	switch {
	case errors.Is(runtimeErr, sunaruntime.ErrRuntimeInUse):
		text = locales.UninstallRuntimeBusy()
	case errors.Is(runtimeErr, sunaruntime.ErrRuntimeUnverified):
		text = locales.UninstallRuntimeUnverified()
	case runtimeErr != nil:
		text = locales.UninstallDataIncomplete()
	}
	if filesErr != nil {
		if text != "" {
			text += "\n\n"
		}
		text += locales.UninstallFilesIncomplete()
	}
	_, _ = mygo.Dialog.Message(mygo.MessageOptions{Type: mygo.MessageWarning,
		Title: locales.UninstallTitle(), Message: locales.UninstallIncomplete(), Detail: text})
}

func macUninstall(parent *mygo.Window, canQuit func() bool) func() {
	if _, _, err := installedMacBundle(); err != nil {
		return nil
	}
	var promptOpen, armed, removeData bool
	var bundle string
	var expected os.FileInfo
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if e.SessionEnding {
			armed = false
			return
		}
		if promptOpen || (armed && !canQuit()) {
			e.PreventDefault()
		}
	})
	mygo.App.OnQuitCanceled(func() { armed = false })
	mygo.App.OnWillQuit(func(e *mygo.QuitEvent) {
		if !armed || e.SessionEnding {
			return
		}
		armed = false
		// 主窗的 OnClose 已先 detach/断开。若 App 本体无法移除，不清用户数据。
		path, info, err := installedMacBundle()
		if err != nil || path != bundle || !os.SameFile(expected, info) || mygo.Shell.TrashItem(bundle) != nil {
			mygo.Dialog.Error(locales.UninstallTitle(), locales.UninstallBundleFailed())
			return
		}
		// 关闭窗口时 MyGo 已保存几何；此后只移除状态文件和语言偏好。
		// 必须先 ClearWindowStates：否则退出时 saveWindowStates 会把刚删掉的文件写回来。
		stateErr := mygo.App.ClearWindowStates()
		mygo.App.SetLocale("")
		home, homeErr := os.UserHomeDir()
		var logErr error
		if homeErr == nil {
			logErr = cleanMacLogs(home)
		}
		filesErr := errors.Join(stateErr, homeErr, logErr, cleanAppFiles(false))
		showUninstallResult(sunaruntime.UninstallFiles(removeData), filesErr)
	})
	return func() {
		if promptOpen || armed {
			return
		}
		if !canQuit() {
			mygo.Dialog.Error(locales.UninstallTitle(), locales.UninstallWaitForWork())
			return
		}
		path, info, err := installedMacBundle()
		if err != nil {
			mygo.Dialog.Error(locales.UninstallTitle(), locales.UninstallBundleFailed())
			return
		}
		promptOpen = true
		defer func() { promptOpen = false }()
		result, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Type: mygo.MessageWarning,
			Title: locales.UninstallTitle(), Message: locales.UninstallTitle(), Detail: locales.UninstallSummary(),
			Buttons: []string{locales.ActionCancel(), locales.UninstallAction()}, DestructiveButtons: []int{1},
			CheckboxLabel: locales.UninstallSharedOption()})
		if err != nil || result.Button != 1 {
			return
		}
		if result.CheckboxChecked {
			confirm, err := mygo.Dialog.Message(mygo.MessageOptions{Parent: parent, Type: mygo.MessageWarning,
				Title: locales.UninstallDeleteSharedTitle(), Message: locales.UninstallDeleteSharedTitle(), Detail: locales.UninstallDeleteSharedDetail(),
				Buttons: []string{locales.ActionCancel(), locales.UninstallDeleteSharedAction()}, DestructiveButtons: []int{1}})
			if err != nil || confirm.Button != 1 {
				return
			}
		}
		if !canQuit() {
			mygo.Dialog.Error(locales.UninstallTitle(), locales.UninstallWaitForWork())
			return
		}
		bundle, expected, removeData, armed = path, info, result.CheckboxChecked, true
		mygo.App.Quit()
	}
}
