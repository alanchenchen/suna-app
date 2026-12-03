package runtime

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

func observePID(pid int) (func() (bool, error), func() string, func(), error) {
	// 只获取等待与有限查询权限；镜像路径和退出状态均来自绑定原进程的 handle。
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
		// ObserveProcess 已排除 PID 0 和无效数值；该 PID 已不存在。
		return func() (bool, error) { return true, nil }, nil, nil, nil
	}
	if err != nil {
		return nil, nil, nil, err
	}
	return func() (bool, error) {
			state, err := windows.WaitForSingleObject(handle, 0)
			if err != nil {
				return false, err
			}
			switch state {
			case windows.WAIT_OBJECT_0:
				return true, nil
			case uint32(windows.WAIT_TIMEOUT):
				return false, nil
			default:
				return false, fmt.Errorf("unexpected process wait result %d", state)
			}
		}, func() string {
			var path [windows.MAX_LONG_PATH]uint16
			size := uint32(len(path))
			// flags=0 返回 Win32 路径，而非 NT 设备路径。
			if err := windows.QueryFullProcessImageName(handle, 0, &path[0], &size); err != nil || size == 0 || size >= uint32(len(path)) {
				return ""
			}
			return windows.UTF16ToString(path[:size])
		}, func() { _ = windows.CloseHandle(handle) }, nil
}
