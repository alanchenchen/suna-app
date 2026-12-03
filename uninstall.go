package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// 清理安装器拥有的文件，不递归删除平台数据目录里的陌生文件。
func cleanAppFiles(includeLogs bool) error {
	config, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	if !filepath.IsAbs(config) {
		return errors.New("invalid App data path")
	}
	parent, err := os.OpenRoot(config)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer parent.Close()
	return cleanAppConfig(parent, includeLogs)
}

func cleanAppConfig(parent *os.Root, includeLogs bool) error {
	return cleanKnownFilesIn(parent, "Suna", func(dir *os.Root) error {
		var logErr error
		if includeLogs {
			logErr = cleanKnownFilesIn(dir, "logs", func(logs *os.Root) error { return removeKnownFiles(logs, "crash.log") })
		}
		return errors.Join(logErr, removeKnownFiles(dir, "window-state.json", "window-state.json.tmp", "locale", "locale.tmp"))
	})
}

func cleanKnownFilesIn(parent *os.Root, base string, clean func(*os.Root) error) error {
	info, err := parent.Lstat(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() || !os.SameFile(info, info) {
		return errors.New("App data path is not a physical directory")
	}
	dir, err := parent.OpenRoot(base)
	if err != nil {
		return err
	}
	defer dir.Close()
	if actual, err := dir.Stat("."); err != nil || !os.SameFile(info, actual) {
		return errors.New("App data directory changed")
	}
	if err := clean(dir); err != nil {
		return err
	}
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil || len(entries) > 0 {
		return err
	}
	if err := dir.Close(); err != nil {
		return err
	}
	if latest, err := parent.Lstat(base); err != nil || !os.SameFile(info, latest) {
		return errors.New("App data directory changed")
	}
	return parent.Remove(base)
}

func removeKnownFiles(dir *os.Root, names ...string) error {
	for _, name := range names {
		file, err := dir.Lstat(name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !file.Mode().IsRegular() {
			return fmt.Errorf("unexpected App file: %s", name)
		}
		if err := dir.Remove(name); err != nil {
			return err
		}
	}
	return nil
}
