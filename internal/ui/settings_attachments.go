package ui

import (
	"errors"
	"fmt"
	"os"

	"github.com/alanchenchen/suna-app/locales"
)

// 只在用户点击时检查；即使没有附件，也不创建目录。
func openAttachments(dir string, open func(string) error) error {
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(locales.SettingsAttachmentsMissing())
	}
	if err != nil {
		return fmt.Errorf("%s%w", locales.SettingsAttachmentsOpenError(), err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%s%s", locales.SettingsAttachmentsOpenError(), dir)
	}
	if err := open(dir); err != nil {
		return fmt.Errorf("%s%w", locales.SettingsAttachmentsOpenError(), err)
	}
	return nil
}
