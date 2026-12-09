package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// 分组模式按工作目录聚合，组和组内都按最近活动倒序。
func TestGroupSessionsByCWD(t *testing.T) {
	list := []protocol.SessionInfo{
		{ID: "a", CWD: "/work/one", UpdatedAt: "2026-12-08T12:00:00Z"},
		{ID: "b", CWD: "/work/two", UpdatedAt: "2026-12-08T11:00:00Z"},
		{ID: "c", CWD: "/work/one", UpdatedAt: "2026-12-08T10:00:00Z"},
		{ID: "d", CWD: "", UpdatedAt: "2026-12-08T09:00:00Z"},
	}
	groups := groupSessions(list, sessionGroupCWD)
	if len(groups) != 3 {
		t.Fatalf("groups = %d, want 3", len(groups))
	}
	// 首次出现的顺序就是组的顺序。
	if groups[0].cwd != "/work/one" || len(groups[0].sessions) != 2 {
		t.Fatalf("first group = %+v", groups[0])
	}
	if groups[0].sessions[0].ID != "a" || groups[0].sessions[1].ID != "c" {
		t.Fatalf("group order = %v", groups[0].sessions)
	}
	if groups[2].cwd != "" {
		t.Fatalf("empty cwd group = %+v", groups[2])
	}
}

// 最近活动模式只有一个组，顺序原样保留。
func TestGroupSessionsRecent(t *testing.T) {
	list := []protocol.SessionInfo{
		{ID: "a", CWD: "/work/one"},
		{ID: "b", CWD: "/work/two"},
	}
	groups := groupSessions(list, sessionGroupRecent)
	if len(groups) != 1 || len(groups[0].sessions) != 2 || groups[0].cwd != "" {
		t.Fatalf("groups = %+v", groups)
	}
	if groups[0].sessions[0].ID != "a" {
		t.Fatal("recent mode reordered the list")
	}
}

// 空 cwd 用通用标题，不显示空字符串。
func TestSessionGroupLabel(t *testing.T) {
	if got := sessionGroupLabel(""); got != locales.CwdDefault() {
		t.Fatalf("empty cwd label = %q", got)
	}
	if got := sessionGroupLabel("/work/one"); got == "" {
		t.Fatal("cwd label is empty")
	}
}

// 相对时间按区间给出不同粒度，无法解析时不显示原文。
func TestRelativeSessionTime(t *testing.T) {
	msg := locales.In("en")
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	tests := []struct {
		name, value, want string
	}{
		{"just now", "2026-12-08T14:59:30Z", msg.TimeJustNow()},
		{"minutes", "2026-12-08T14:30:00Z", msg.TimeMinutesAgo("30")},
		{"hours", "2026-12-08T12:00:00Z", msg.TimeHoursAgo("3")},
		{"yesterday", "2026-12-07T10:00:00Z", msg.TimeYesterday()},
		{"days", "2026-12-04T10:00:00Z", msg.TimeDaysAgo("4")},
		{"empty", "", ""},
		{"invalid", "not a time", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := relativeSessionTime(msg, tt.value, now); got != tt.want {
				t.Fatalf("relativeSessionTime(%q) = %q, want %q", tt.value, got, tt.want)
			}
		})
	}
}

// 分组模式下目录已在组标题里，行内只显示时间。
func TestSessionMeta(t *testing.T) {
	msg := locales.In("en")
	now := time.Date(2026, 12, 8, 15, 0, 0, 0, time.UTC)
	info := protocol.SessionInfo{CWD: "/work/one", UpdatedAt: "2026-12-08T14:00:00Z"}

	recent := sessionMeta(msg, info, sessionGroupRecent, "one", now)
	if recent == "" || recent == msg.TimeHoursAgo("1") {
		t.Fatalf("recent meta = %q, want folder and time", recent)
	}
	grouped := sessionMeta(msg, info, sessionGroupCWD, "one", now)
	if grouped != msg.TimeHoursAgo("1") {
		t.Fatalf("grouped meta = %q, want time only", grouped)
	}
}
