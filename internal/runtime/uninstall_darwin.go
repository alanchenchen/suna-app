package runtime

import (
	"io/fs"
	"os"
	"strings"
	"syscall"

	"golang.org/x/sys/unix"
)

func safeUninstallDir(info, root fs.FileInfo) bool {
	a, aok := info.Sys().(*syscall.Stat_t)
	b, bok := root.Sys().(*syscall.Stat_t)
	return info.IsDir() && aok && bok && a.Dev == b.Dev
}

func checkRuntimeStopped() error {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.all")
	if err != nil {
		return err
	}
	for _, p := range procs {
		if p.Proc.P_pid == int32(os.Getpid()) || p.Proc.P_pid <= 0 || p.Proc.P_stat == 5 { // SZOMB
			continue
		}
		name := make([]byte, len(p.Proc.P_comm))
		for i, ch := range p.Proc.P_comm {
			name[i] = byte(ch)
		}
		if runtimeProcessName(strings.TrimRight(string(name), "\x00")) {
			return ErrRuntimeInUse
		}
	}
	return nil
}
