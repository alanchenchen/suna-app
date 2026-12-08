package ui

import (
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
)

// sessionGroupMode 是侧栏会话的排列方式。
//
// 只影响展示顺序，不改变 catalog 本身：切换是临时的，不写任何配置。
type sessionGroupMode uint8

const (
	// sessionGroupRecent 把当前会话固定首位，其余按最近活动倒序。
	sessionGroupRecent sessionGroupMode = iota
	// sessionGroupCWD 按工作目录分组，组内按最近活动倒序。
	sessionGroupCWD
)

// sessionGroup 是侧栏里的一组会话。
type sessionGroup struct {
	// cwd 是组的工作目录；最近活动模式下为空。
	cwd string
	// sessions 已按组内顺序排好。
	sessions []protocol.SessionInfo
}

// groupSessions 按模式排列会话。
//
// 分组模式下当前会话不再强制置顶：置顶会把它所在的组拉到最上面，
// 目录顺序就乱了。当前会话靠高亮和左侧标记区分。
func groupSessions(list []protocol.SessionInfo, mode sessionGroupMode) []sessionGroup {
	if len(list) == 0 {
		return nil
	}
	if mode == sessionGroupRecent {
		return []sessionGroup{{sessions: list}}
	}
	// 组按组内最近活动倒序；组内同样倒序。list 已按 UpdatedAt 排过，
	// 首次出现的顺序就是组的顺序。
	index := make(map[string]int, len(list))
	groups := make([]sessionGroup, 0, 4)
	for _, info := range list {
		key := strings.TrimSpace(info.CWD)
		if i, ok := index[key]; ok {
			groups[i].sessions = append(groups[i].sessions, info)
			continue
		}
		index[key] = len(groups)
		groups = append(groups, sessionGroup{cwd: key, sessions: []protocol.SessionInfo{info}})
	}
	return groups
}

// sessionGroupLabel 返回组标题。
//
// 未设置 cwd 的会话归到一个通用组，而不是显示空标题。
func sessionGroupLabel(cwd string) string {
	if strings.TrimSpace(cwd) == "" {
		return locales.CwdDefault()
	}
	return displayCWD(cwd)
}

// relativeSessionTime 把会话的 updated_at 变成相对时间。
//
// 用相对时间而不是绝对时刻：侧栏是扫一眼判断"刚才/昨天/很久以前"的地方，
// 精确到分钟的时间戳反而要读。无法解析时返回空，不显示原文。
func relativeSessionTime(msg locales.Messages, value string, now time.Time) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		parsed, err = time.Parse(time.RFC3339, value)
	}
	if err != nil {
		return ""
	}
	elapsed := now.Sub(parsed)
	if elapsed < 0 {
		elapsed = 0
	}
	switch {
	case elapsed < time.Minute:
		return msg.TimeJustNow()
	case elapsed < time.Hour:
		return msg.TimeMinutesAgo(strconv.Itoa(int(elapsed.Minutes())))
	case elapsed < 24*time.Hour:
		return msg.TimeHoursAgo(strconv.Itoa(int(elapsed.Hours())))
	case elapsed < 48*time.Hour:
		return msg.TimeYesterday()
	case elapsed < 30*24*time.Hour:
		return msg.TimeDaysAgo(strconv.Itoa(int(elapsed.Hours() / 24)))
	default:
		return parsed.Format("2006-01-02")
	}
}

// sessionMeta 返回会话行第二行的内容：目录与最近活动时间。
//
// 分组模式下目录已经在组标题里，只显示时间，避免每行重复同一路径。
func sessionMeta(msg locales.Messages, info protocol.SessionInfo, mode sessionGroupMode, now time.Time) string {
	parts := make([]string, 0, 2)
	if mode == sessionGroupRecent {
		if cwd := strings.TrimSpace(info.CWD); cwd != "" {
			parts = append(parts, displayCWD(cwd))
		}
	}
	if updated := relativeSessionTime(msg, info.UpdatedAt, now); updated != "" {
		parts = append(parts, updated)
	}
	return strings.Join(parts, " · ")
}

// sortSessionsByActivity 按最近活动倒序，供分组前使用。
func sortSessionsByActivity(list []protocol.SessionInfo) []protocol.SessionInfo {
	out := append([]protocol.SessionInfo(nil), list...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		return out[i].ID < out[j].ID
	})
	return out
}
