// Package version 提供构建版本号。
//
// 版本号来源以 Git tag 为准：打包脚本在构建前把 tag 版本写入 mygo.json 的
// version 字段，代码里不维护固定版本号。
package version

import (
	"github.com/egoist/mygo"
	"golang.org/x/mod/semver"
)

// Current 返回当前构建的版本号。
//
// 开发构建（go run / go build）没有链接版本，返回 "dev"。
func Current() string {
	if v := mygo.App.Version(); v != "" {
		return v
	}
	return "dev"
}

// IsUpdateRelaunch 只接受指向当前正式构建的单个临时参数。参数不携带 Runtime 版本。
func IsUpdateRelaunch(args []string, current string) bool {
	tag := "v" + current
	return len(args) == 1 && args[0] == "--suna-app-update="+current &&
		semver.IsValid(tag) && semver.Canonical(tag) == tag
}
