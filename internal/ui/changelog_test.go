package ui

import (
	"strings"
	"testing"
)

// 更新记录只取当前版本那一段，不把其它版本一起带出来。
func TestReleaseNotesPicksOneSection(t *testing.T) {
	const changelog = `# 更新日志

说明文字，不属于任何版本。

## 0.3.0

- 新功能甲
- 修复乙

## 0.2.2

- 旧版本内容
`
	got := releaseNotes(changelog, "0.3.0")
	if !strings.Contains(got, "新功能甲") || !strings.Contains(got, "修复乙") {
		t.Fatalf("notes = %q, want this version's entries", got)
	}
	if strings.Contains(got, "旧版本内容") || strings.Contains(got, "说明文字") {
		t.Fatalf("notes leaked other sections: %q", got)
	}
}

// 兼容 Keep a Changelog 的 "[1.2.0]" 写法与版本后的日期。
func TestReleaseNotesAcceptsBracketsAndDate(t *testing.T) {
	const changelog = "## [1.2.0] - 2026-01-02\n\n- 甲\n\n## 1.1.0\n\n- 乙\n"
	if got := releaseNotes(changelog, "v1.2.0"); !strings.Contains(got, "甲") || strings.Contains(got, "乙") {
		t.Fatalf("notes = %q", got)
	}
}

// 找不到该版本时返回空，不猜、不回退到最新版本。
func TestReleaseNotesMissingVersion(t *testing.T) {
	if got := releaseNotes("## 1.0.0\n\n- 甲\n", "9.9.9"); got != "" {
		t.Fatalf("notes = %q, want empty", got)
	}
	if got := releaseNotes("", "1.0.0"); got != "" {
		t.Fatalf("empty changelog gave %q", got)
	}
}
