package runtime

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

func safeUninstallDir(info, _ fs.FileInfo) bool {
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return info.IsDir() && ok && attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0
}

func checkRuntimeStopped() error {
	s, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(s)
	e := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err := windows.Process32First(s, &e); ; err = windows.Process32Next(s, &e) {
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return nil
		}
		if err != nil {
			return err
		}
		if e.ProcessID != uint32(os.Getpid()) && runtimeProcessName(windows.UTF16ToString(e.ExeFile[:])) {
			return ErrRuntimeInUse
		}
	}
}
