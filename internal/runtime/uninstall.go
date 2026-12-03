package runtime

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var (
	ErrRuntimeInUse      = errors.New("Suna Runtime is still running or could not be checked")
	ErrRuntimeUnverified = errors.New("Runtime installation could not be verified")
)

// UninstallFiles 不启动 Runtime，不访问私有 daemon 端点，也不终止进程。
// 未确认的旧安装、替换过的二进制及正在使用的数据一律保留。
func UninstallFiles(removeData bool) error {
	installMu.Lock()
	defer installMu.Unlock()
	return uninstallFiles(managedBinaryPath(), removeData, func() error {
		// App 刚退出时允许 daemon 自然收尾；不发 stop、signal 或 cancel。
		deadline := time.Now().Add(5 * time.Second)
		for {
			err := checkRuntimeStopped()
			if err == nil || !errors.Is(err, ErrRuntimeInUse) || time.Now().After(deadline) {
				return err
			}
			time.Sleep(200 * time.Millisecond)
		}
	})
}

func uninstallFiles(binary string, removeData bool, stopped func() error) error {
	if !filepath.IsAbs(binary) || filepath.Base(filepath.Dir(binary)) != ".suna" {
		return errors.New("cannot resolve Suna data directory")
	}
	home, err := os.OpenRoot(filepath.Dir(filepath.Dir(binary)))
	if err != nil {
		return err
	}
	defer home.Close()
	info, err := home.Lstat(".suna")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	parent, err := home.Stat(".")
	if err != nil || !safeUninstallDir(info, parent) || !os.SameFile(info, info) {
		return ErrRuntimeUnverified
	}
	data, err := openUninstallDir(home, ".suna", info)
	if err != nil {
		return err
	}
	defer data.Close()

	name := filepath.Base(binary)
	file, err := data.Lstat(name)
	hasBinary := err == nil
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if hasBinary {
		if err := verifiedInstalledFile(data, name, file); err != nil {
			return fmt.Errorf("%w: %v", ErrRuntimeUnverified, err)
		}
		// 用户可能把托管路径加进了 PATH，或用链接作为自己的 TUI 入口。
		if runtimeOnUserPath(file, name) {
			return ErrRuntimeUnverified
		}
	}
	if !removeData && !hasBinary {
		return removeReceipt(data)
	}
	var plan []uninstallEntry
	if removeData {
		plan, err = planUninstallTree(data, info, name)
		if err != nil {
			return err
		}
	}
	if err := stopped(); err != nil {
		return fmt.Errorf("%w: %v", ErrRuntimeInUse, err)
	}
	if !unchangedUninstallDir(home, ".suna", info) {
		return ErrRuntimeUnverified
	}
	latest, err := data.Lstat(name)
	if hasBinary && (err != nil || !os.SameFile(file, latest) || latest.Size() != file.Size() || !latest.ModTime().Equal(file.ModTime())) ||
		!hasBinary && !errors.Is(err, fs.ErrNotExist) {
		return ErrRuntimeUnverified
	}
	if removeData {
		// 只移除列入清单的同一文件；新增文件会让其目录保持非空，不会被递归扫掉。
		if err := removeUninstallPlan(data, plan); err != nil {
			return err
		}
		if err := data.Close(); err != nil {
			return err
		}
		if !unchangedUninstallDir(home, ".suna", info) {
			return ErrRuntimeUnverified
		}
		return home.Remove(".suna")
	}
	if err := data.Remove(name); err != nil {
		return err
	}
	return removeReceipt(data)
}

func removeReceipt(data *os.Root) error {
	info, err := data.Lstat(receiptName)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return ErrRuntimeUnverified
	}
	return data.Remove(receiptName)
}

func runtimeOnUserPath(file fs.FileInfo, name string) bool {
	matches := func(path string) bool {
		info, err := os.Stat(path)
		return err == nil && os.SameFile(file, info)
	}
	if path, err := lookPath("suna"); err == nil && matches(path) {
		return true
	}
	for _, path := range wellKnownPaths() {
		if matches(path) || (isWindows() && matches(path+".exe")) {
			return true
		}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir != "" && matches(filepath.Join(dir, name)) {
			return true
		}
	}
	return false
}

func openUninstallDir(parent *os.Root, name string, expected fs.FileInfo) (*os.Root, error) {
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	actual, err := dir.Stat(".")
	if err != nil || !os.SameFile(expected, actual) || !unchangedUninstallDir(parent, name, expected) {
		_ = dir.Close()
		return nil, ErrRuntimeUnverified
	}
	return dir, nil
}

func unchangedUninstallDir(parent *os.Root, name string, expected fs.FileInfo) bool {
	info, err := parent.Lstat(name)
	return err == nil && safeUninstallDir(info, expected) && os.SameFile(expected, info)
}

type uninstallEntry struct {
	path string
	info fs.FileInfo
}

func planUninstallTree(data *os.Root, root fs.FileInfo, binary string) ([]uninstallEntry, error) {
	var plan []uninstallEntry
	err := fs.WalkDir(data.FS(), ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if path == "." {
			return nil
		}
		local := filepath.FromSlash(path)
		info, err := data.Lstat(local)
		if err != nil {
			return err
		}
		if !os.SameFile(info, info) || info.IsDir() != d.IsDir() {
			return ErrRuntimeUnverified
		}
		if info.IsDir() {
			if !safeUninstallDir(info, root) {
				return ErrRuntimeUnverified
			}
		} else if !info.Mode().IsRegular() && info.Mode()&fs.ModeSocket == 0 {
			// 共享目录里的链接或特殊文件交给用户核对，不尝试递归清除。
			return ErrRuntimeUnverified
		}
		// 保留自装 TUI，包括旧的 bin/suna 或符号链接入口。
		if path != binary && !info.IsDir() && runtimeProcessName(d.Name()) {
			return ErrRuntimeUnverified
		}
		plan = append(plan, uninstallEntry{local, info})
		return nil
	})
	return plan, err
}

func removeUninstallPlan(data *os.Root, plan []uninstallEntry) error {
	// WalkDir 先列出父目录，反向删除时子项先于父目录。
	for i := len(plan) - 1; i >= 0; i-- {
		item := plan[i]
		actual, err := data.Lstat(item.path)
		if err != nil {
			return err
		}
		if !os.SameFile(item.info, actual) || actual.Mode().Type() != item.info.Mode().Type() ||
			!actual.IsDir() && (actual.Size() != item.info.Size() || !actual.ModTime().Equal(item.info.ModTime())) {
			return ErrRuntimeUnverified
		}
		if err := data.Remove(item.path); err != nil {
			return err
		}
	}
	return nil
}

func runtimeProcessName(name string) bool {
	switch strings.ToLower(name) {
	case "suna", "suna.exe", "sunad", "sunad.exe":
		return true
	default:
		return false
	}
}
