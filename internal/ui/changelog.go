package ui

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/alanchenchen/suna-app/internal/version"
	"github.com/egoist/mygo"
)

// changelogName 是随包发布的更新日志文件名。
//
// 它由 mygo.json 的 updates.changelog 指定并打进资源目录，与发布用的是
// 同一份文件：App 里看到的就是 Release 正文里的那段。
const changelogName = "CHANGELOG.md"

// currentReleaseNotes 返回当前版本的更新记录，读不到时返回空。
func currentReleaseNotes() string {
	path, err := mygo.App.Path(mygo.PathResources)
	if err != nil || path == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(path, changelogName))
	if err != nil {
		return ""
	}
	return releaseNotes(string(data), version.Current())
}

// releaseNotes 从 Markdown 更新日志里取出某个版本的小节。
//
// 与 MyGo 发布时切更新说明的规则一致：标题为 "## <version>"，
// 也接受 Keep a Changelog 的 "## [<version>]"，版本后可跟日期或其它文字。
// 不引入 Markdown 解析器：这里只需要按二级标题分段。
func releaseNotes(changelog, ver string) string {
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if ver == "" {
		return ""
	}
	var notes []string
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		rest, isHeading := strings.CutPrefix(line, "## ")
		if isHeading {
			if in {
				break
			}
			fields := strings.Fields(rest)
			in = len(fields) > 0 && strings.TrimPrefix(headingVersion(fields[0]), "v") == ver
			continue
		}
		if in {
			notes = append(notes, line)
		}
	}
	return strings.TrimSpace(strings.Join(notes, "\n"))
}

// headingVersion 取标题开头的版本号，兼容 "[1.2.0]" 与 "[1.2.0](链接)"。
func headingVersion(s string) string {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, _, _ = strings.Cut(rest, "]")
	}
	return s
}
