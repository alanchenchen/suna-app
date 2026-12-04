package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var appTagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-[0-9A-Za-z.-]+)?$`)
var runtimeTagPattern = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// releaseInfoName 是 App 自己的发版元信息，与安装包并列发布。
//
// 不写进 MyGo 的更新清单：清单由框架生成和校验，App 只在需要时单独读这一份。
const releaseInfoName = "suna-app-info.json"

// changelogName 是更新说明的唯一来源：MyGo 从中取清单 notes，
// 这里取同一段作为 GitHub Release 正文。
const changelogName = "CHANGELOG.md"

// releaseInfo 是 App 的发版元信息，与同一 tag 的安装包一起发布。
//
// 它不签名，也不授权任何安装：只说明这个 App 版本验收过哪个 Runtime。
type releaseInfo struct {
	Version        string `json:"version"`
	RuntimeVersion string `json:"runtime_version"`
}

// readReleaseInfo 读取仓库里的发版元信息，它是配套 Runtime 版本的唯一来源。
func readReleaseInfo(path string) (releaseInfo, error) {
	var info releaseInfo
	data, err := os.ReadFile(path)
	if err != nil {
		return info, err
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("invalid %s: %w", path, err)
	}
	if !runtimeTagPattern.MatchString(info.RuntimeVersion) {
		return info, fmt.Errorf("%s must hold a stable Runtime version", path)
	}
	return info, nil
}

// writeReleaseInfo 把元信息写进发布目录，版本取自 tag。
func writeReleaseInfo(dest, version, runtimeTag string) error {
	info := releaseInfo{Version: version, RuntimeVersion: runtimeTag}
	data, err := json.MarshalIndent(info, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dest, releaseInfoName), append(data, '\n'), 0644)
}

// changelogNotes 取 CHANGELOG 中 version 对应的段落。
//
// 与 MyGo 的 update.ReleaseNotes 同一规则：`## 1.2.0` 或
// `## [1.2.0](link) - 2026-01-01`，到下一个二级标题为止。
// 两边读同一段，Release 页面与 App 内显示的说明不会漂移。
func changelogNotes(changelog, version string) (string, error) {
	version = strings.TrimPrefix(strings.TrimSpace(version), "v")
	var notes []string
	in := false
	for _, line := range strings.Split(strings.ReplaceAll(changelog, "\r\n", "\n"), "\n") {
		rest, ok := strings.CutPrefix(line, "## ")
		if ok {
			if in {
				break
			}
			fields := strings.Fields(rest)
			in = len(fields) > 0 && headingVersion(fields[0]) == version
			continue
		}
		if in {
			notes = append(notes, line)
		}
	}
	text := strings.TrimSpace(strings.Join(notes, "\n"))
	if text == "" {
		return "", fmt.Errorf("%s has no notes for %s: add a \"## %s\" section", changelogName, version, version)
	}
	return text + "\n", nil
}

// headingVersion 取标题开头的版本号，兼容 `[1.2.0]` 与 `[1.2.0](link)`。
func headingVersion(s string) string {
	if rest, ok := strings.CutPrefix(s, "["); ok {
		s, _, _ = strings.Cut(rest, "]")
	}
	return strings.TrimPrefix(s, "v")
}

// checkRelease 校验 tag 与仓库里三处版本声明一致，并返回配套 Runtime 版本。
//
// 版本在提交时就写死在仓库里，CI 不改写任何文件：tag 只是给这次提交命名。
func checkRelease(tag string) (releaseInfo, error) {
	var info releaseInfo
	if !appTagPattern.MatchString(tag) {
		return info, fmt.Errorf("invalid App version tag")
	}
	version := strings.TrimPrefix(tag, "v")
	c, err := readConfig("mygo.json")
	if err != nil {
		return info, err
	}
	if c.Version != version {
		return info, fmt.Errorf("mygo.json is version %q, not %q", c.Version, version)
	}
	if info, err = readReleaseInfo(releaseInfoName); err != nil {
		return info, err
	}
	if info.Version != version {
		return info, fmt.Errorf("%s is for version %q, not %q", releaseInfoName, info.Version, version)
	}
	changelog, err := os.ReadFile(changelogName)
	if err != nil {
		return info, err
	}
	if _, err := changelogNotes(string(changelog), version); err != nil {
		return info, err
	}
	return info, nil
}

// writeMetadata 为发布工作流输出配套 Runtime 版本与是否预发布。
func writeMetadata(tag string) error {
	info, err := checkRelease(tag)
	if err != nil {
		return err
	}
	out, err := os.OpenFile(os.Getenv("GITHUB_OUTPUT"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "runtime_version=%s\nprerelease=%t\n", info.RuntimeVersion, strings.Contains(tag, "-"))
	closeErr := out.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// printNotes 把 tag 对应版本的更新说明写到标准输出，供 Release 正文使用。
func printNotes(tag string) error {
	if _, err := checkRelease(tag); err != nil {
		return err
	}
	changelog, err := os.ReadFile(changelogName)
	if err != nil {
		return err
	}
	notes, err := changelogNotes(string(changelog), tag)
	if err != nil {
		return err
	}
	_, err = os.Stdout.WriteString(notes)
	return err
}
