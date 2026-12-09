package session

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// newStore 构造一个不连 Runtime 的 Store，用于验证纯状态逻辑。
func newStore() *Store {
	return &Store{sessions: make(map[string]protocol.SessionInfo)}
}

// catalog 增量必须按 id 覆盖，而不是追加重复条目。
func TestMergeUpserts(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{ID: "s1", Title: "旧", MessageCount: 1})
	s.merge(protocol.SessionInfo{ID: "s1", Title: "新", MessageCount: 2})
	s.merge(protocol.SessionInfo{ID: "s2", Title: "另一个"})

	list := s.List()
	if len(list) != 2 {
		t.Fatalf("List() = %d entries, want 2", len(list))
	}
	for _, info := range list {
		if info.ID == "s1" && (info.Title != "新" || info.MessageCount != 2) {
			t.Fatalf("s1 = %+v, want 新 with 2 messages", info)
		}
	}
}

// 别的客户端删了会话：session.updated 表达不了删除，
// 不处理会让本地列表一直留着已不存在的行。
func TestSessionDeletedRemovesFromCatalog(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{ID: "s1"})
	s.merge(protocol.SessionInfo{ID: "s2"})
	s.HandleNotification(protocol.Notification{
		Method: protocol.NotifySessionDeleted,
		Params: []byte(`{"session_id":"s1"}`),
	})
	if _, ok := s.Lookup("s1"); ok {
		t.Fatal("deleted session still in catalog")
	}
	if _, ok := s.Lookup("s2"); !ok {
		t.Fatal("unrelated session was removed")
	}
}

func TestListOrderStableWhenTimestampsTie(t *testing.T) {
	s := newStore()
	for _, id := range []string{"c", "b", "a"} {
		s.merge(protocol.SessionInfo{ID: id, UpdatedAt: "2026-12-01T10:00:00Z"})
	}
	s.merge(protocol.SessionInfo{ID: "newest", UpdatedAt: "2026-12-01T10:00:01Z"})
	for range 20 {
		for i, id := range []string{"newest", "a", "b", "c"} {
			if got := s.List()[i].ID; got != id {
				t.Fatalf("row %d: got %q, want %q", i, got, id)
			}
		}
	}
}

// 当前会话固定在首位：Runtime 每轮对话都会更新 updated_at，
// 不固定的话正在看的行会突然跳走。
func TestListKeepsCurrentSessionFirst(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{ID: "old", UpdatedAt: "2026-12-01T09:00:00Z"})
	s.merge(protocol.SessionInfo{ID: "current", UpdatedAt: "2026-12-01T10:00:00Z"})
	s.merge(protocol.SessionInfo{ID: "newer", UpdatedAt: "2026-12-01T11:00:00Z"})
	s.currentID = "current"

	if got := s.List()[0].ID; got != "current" {
		t.Fatalf("first row = %q, want the current session", got)
	}
	// 其余仍按最近活动倒序。
	for i, want := range []string{"newer", "old"} {
		if got := s.List()[i+1].ID; got != want {
			t.Fatalf("row %d = %q, want %q", i+1, got, want)
		}
	}
}

// 没有当前会话时完全按时间排序。
func TestListWithoutCurrentUsesActivity(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{ID: "a", UpdatedAt: "2026-12-01T09:00:00Z"})
	s.merge(protocol.SessionInfo{ID: "b", UpdatedAt: "2026-12-01T11:00:00Z"})
	for i, want := range []string{"b", "a"} {
		if got := s.List()[i].ID; got != want {
			t.Fatalf("row %d = %q, want %q", i, got, want)
		}
	}
}

// 空 ID 的增量必须被忽略，避免污染 catalog。
func TestMergeIgnoresEmptyID(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{ID: "", Title: "幽灵"})
	if got := s.Count(); got != 0 {
		t.Fatalf("Count() = %d, want 0", got)
	}
}

// 最近会话必须跳过 running 的会话，避免抢占其它客户端正在运行的 run。
func TestRecentIDSkipsRunning(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{
		ID: "busy", Status: protocol.SessionStatusRunning, LastAttachedAt: "2026-12-01T10:00:00Z",
	})
	s.merge(protocol.SessionInfo{
		ID: "idle-old", Status: protocol.SessionStatusIdle, LastAttachedAt: "2026-11-01T10:00:00Z",
	})
	if got, want := s.RecentID(), "idle-old"; got != want {
		t.Fatalf("RecentID() = %q, want %q", got, want)
	}
}

// 最近会话优先 last_attached_at，缺失时回退 updated_at。
func TestRecentIDPrefersLastAttached(t *testing.T) {
	s := newStore()
	s.merge(protocol.SessionInfo{
		ID: "a", Status: protocol.SessionStatusIdle,
		LastAttachedAt: "2026-11-01T10:00:00Z", UpdatedAt: "2026-12-01T10:00:00Z",
	})
	s.merge(protocol.SessionInfo{
		ID: "b", Status: protocol.SessionStatusIdle,
		LastAttachedAt: "2026-12-01T09:00:00Z", UpdatedAt: "2026-10-01T10:00:00Z",
	})
	if got, want := s.RecentID(), "b"; got != want {
		t.Fatalf("RecentID() = %q, want %q", got, want)
	}
}

// 没有可用会话时返回空字符串，调用方据此保持空状态而不创建空会话。
func TestRecentIDEmpty(t *testing.T) {
	s := newStore()
	if got := s.RecentID(); got != "" {
		t.Fatalf("RecentID() = %q, want empty", got)
	}
}

// 默认工作目录必须是用户目录，用户不需要理解 cwd 概念。
func TestDefaultCWDIsHome(t *testing.T) {
	got := DefaultCWD()
	if got == "" || got == "." {
		t.Fatalf("DefaultCWD() = %q, want user home", got)
	}
}
