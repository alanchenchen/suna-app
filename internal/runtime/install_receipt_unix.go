//go:build unix

package runtime

import (
	"fmt"
	"os"
	"syscall"
)

func installedFileID(f *os.File) (string, error) {
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	s, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return "", fmt.Errorf("unavailable Runtime file identity")
	}
	return fmt.Sprintf("%x:%x", s.Dev, s.Ino), nil
}
