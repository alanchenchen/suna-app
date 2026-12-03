//go:build !darwin && !windows

package runtime

import "io/fs"

func safeUninstallDir(info, _ fs.FileInfo) bool { return false }
func checkRuntimeStopped() error                { return ErrRuntimeInUse }
