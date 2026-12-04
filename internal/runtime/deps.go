package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
)

// lookPath 是 exec.LookPath 的薄包装，便于测试替换。
var lookPath = exec.LookPath

// userHomeDir 是 os.UserHomeDir 的薄包装，便于测试替换。
var userHomeDir = os.UserHomeDir

// osStat 是 os.Stat 的薄包装，便于测试替换。
var osStat = os.Stat

// pathSeparator 是当前平台的路径分隔符。
const pathSeparator = filepath.Separator
