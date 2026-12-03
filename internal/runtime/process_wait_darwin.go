package runtime

import (
	"bytes"
	"errors"
	"sync"
	"syscall"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

var loadProcPIDPath = sync.OnceValue(func() func(int32, *byte, uint32) int32 {
	lib, err := purego.Dlopen("/usr/lib/libproc.dylib", purego.RTLD_LOCAL|purego.RTLD_NOW)
	if err != nil {
		return nil
	}
	// RegisterLibFunc 在符号缺失时 panic；身份不可查则禁用更新，而非影响连接。
	sym, err := purego.Dlsym(lib, "proc_pidpath")
	if err != nil || sym == 0 {
		_ = purego.Dlclose(lib)
		return nil
	}
	// 成功时保留库，供进程生命周期内的后续观察调用。
	var procPIDPath func(int32, *byte, uint32) int32
	purego.RegisterFunc(&procPIDPath, sym)
	return procPIDPath
})

func observePID(pid int) (func() (bool, error), func() string, func(), error) {
	probe := func() (bool, error) {
		// signal 0 只查询 PID，永远不投递信号；ESRCH 才能确认不存在。
		err := syscall.Kill(pid, 0)
		if errors.Is(err, syscall.ESRCH) {
			return true, nil
		}
		return false, err
	}
	exited, err := probe()
	if exited || err != nil {
		return probe, nil, nil, err
	}
	// Darwin 无可等待的进程 handle；用原进程启动时间拒绝 PID 被复用后的镜像查询。
	original, ok := processStart(pid)
	if !ok {
		return probe, nil, nil, nil
	}
	return probe, func() string {
		procPIDPath := loadProcPIDPath()
		if procPIDPath == nil {
			return ""
		}
		var path [4096]byte // PROC_PIDPATHINFO_MAXSIZE
		n := procPIDPath(int32(pid), &path[0], uint32(len(path)))
		end := bytes.IndexByte(path[:], 0)
		if n <= 0 || int(n) >= len(path) || end <= 0 {
			return ""
		}
		if start, ok := processStart(pid); !ok || start != original {
			return ""
		}
		return string(path[:end])
	}, nil, nil
}

func processStart(pid int) (unix.Timeval, bool) {
	info, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if err != nil || info.Proc.P_pid != int32(pid) || info.Proc.P_starttime.Sec <= 0 {
		return unix.Timeval{}, false
	}
	return info.Proc.P_starttime, true
}
