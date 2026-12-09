// Package session 维护 Session catalog 与当前 attach 的会话归属。
//
// 它把 Runtime 的 session.* method 与 session.updated notification 收敛成一份
// 本地只读快照，供 UI 直接消费。本包不持有第二份业务数据：所有字段都来自
// Runtime，App 只在内存中缓存最近一次快照。
package session

import (
	"context"
	"fmt"
	"os"
	"sort"
	"sync"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

// Store 持有 Session catalog 与当前 attach 的会话。
//
// 并发：所有导出方法都可在任意 goroutine 调用；内部用一把锁保护 catalog
// 与 currentID，回调在锁外执行，避免 UI 更新阻塞协议分发。
type Store struct {
	conn *runtime.Conn

	mu        sync.RWMutex
	sessions  map[string]protocol.SessionInfo
	currentID string
	// current 只保留会话元数据；attach/create 的历史直接交给时间线。
	current *protocol.SessionInfo

	// onChange 在 catalog 或当前会话变化时触发，供 UI 请求重绘。
	onChange func()
}

// New 创建 Store 并注册 session.updated 增量处理。
func New(conn *runtime.Conn) *Store {
	s := &Store{conn: conn, sessions: make(map[string]protocol.SessionInfo)}
	return s
}

// SetOnChange 注册变化回调；回调在调用方 goroutine 上执行，必须快速返回。
func (s *Store) SetOnChange(fn func()) {
	s.mu.Lock()
	s.onChange = fn
	s.mu.Unlock()
}

func (s *Store) notifyChange() {
	s.mu.RLock()
	fn := s.onChange
	s.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// HandleNotification 处理 session.* 通知；返回是否已消费。
func (s *Store) HandleNotification(notification protocol.Notification) bool {
	switch notification.Method {
	case protocol.NotifySessionUpdated:
		var params struct {
			Session protocol.SessionInfo `json:"session"`
		}
		if err := decode(notification.Params, &params); err != nil {
			return true
		}
		s.merge(params.Session)
		s.notifyChange()
		return true
	case protocol.NotifySessionDeleted:
		// 别的客户端删了会话：session.updated 表达不了删除，
		// 不处理会让本地列表一直留着已不存在的行。
		var params protocol.SessionDeletedParams
		if err := decode(notification.Params, &params); err != nil {
			return true
		}
		s.remove(params.SessionID)
		s.notifyChange()
		return true
	case protocol.NotifySessionUserMessage:
		// 用户消息由 timeline 消费；这里只标记 catalog 可能变化。
		return false
	}
	return false
}

// remove 从 catalog 移除一个会话。
//
// 只动 catalog：协议不允许删除当前 attached 的会话，所以这里不会
// 遇到 currentID 命中；若将来变了，由上层按权威快照恢复 attachment。
func (s *Store) remove(sessionID string) {
	if sessionID == "" {
		return
	}
	s.mu.Lock()
	delete(s.sessions, sessionID)
	s.mu.Unlock()
}

// merge 按 id 合并一条 catalog 增量，同时更新当前会话的元数据。
func (s *Store) merge(info protocol.SessionInfo) {
	if info.ID == "" {
		return
	}
	s.mu.Lock()
	s.mergeLocked(info)
	s.mu.Unlock()
}

func (s *Store) mergeLocked(info protocol.SessionInfo) {
	s.sessions[info.ID] = info
	if s.current != nil && s.currentID == info.ID {
		// Current 的旧快照可能仍被 UI 读取，替换指针而非修改旧版本。
		s.current = &info
	}
}

// Lookup 返回指定会话的权威 catalog 元数据，即使它未附着。
func (s *Store) Lookup(id string) (protocol.SessionInfo, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	info, ok := s.sessions[id]
	return info, ok
}

// Refresh 拉取一次完整 catalog 快照，覆盖本地缓存。
func (s *Store) Refresh(ctx context.Context) error {
	var result protocol.SessionListResult
	if err := s.conn.CallInto(ctx, protocol.MethodSessionList, protocol.SessionListParams{}, &result); err != nil {
		return err
	}
	s.mu.Lock()
	s.sessions = make(map[string]protocol.SessionInfo, len(result.Sessions))
	for _, info := range result.Sessions {
		s.sessions[info.ID] = info
	}
	s.mu.Unlock()
	s.notifyChange()
	return nil
}

// List 返回 catalog 副本：当前会话固定在首位，其余按最近活动倒序。
//
// 不把当前会话也交给时间戳排序：Runtime 每轮对话都会更新 updated_at，
// 正在看的行会突然跳走，看起来像列表在动。固定它，其余保持最新优先。
func (s *Store) List() []protocol.SessionInfo {
	s.mu.RLock()
	out := make([]protocol.SessionInfo, 0, len(s.sessions))
	for _, info := range s.sessions {
		out = append(out, info)
	}
	current := s.currentID
	s.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool {
		// 当前会话永远在前，不受时间戳影响。
		if (out[i].ID == current) != (out[j].ID == current) {
			return out[i].ID == current
		}
		if out[i].UpdatedAt != out[j].UpdatedAt {
			return out[i].UpdatedAt > out[j].UpdatedAt
		}
		// 时间戳相同也要保持行位置稳定，不能让 map 遍历顺序影响点击命中。
		return out[i].ID < out[j].ID
	})
	return out
}

// Count 返回 catalog 中的会话数量。
func (s *Store) Count() int {
	s.mu.RLock()
	n := len(s.sessions)
	s.mu.RUnlock()
	return n
}

// Current 返回当前附着会话的只读元数据，未附着时返回 nil。
func (s *Store) Current() *protocol.SessionInfo {
	s.mu.RLock()
	current := s.current
	s.mu.RUnlock()
	return current
}

// CurrentID 返回当前 attach 的会话 ID。
func (s *Store) CurrentID() string {
	s.mu.RLock()
	id := s.currentID
	s.mu.RUnlock()
	return id
}

// Attach 切换到已有会话并把完整快照一次性交给调用方。
func (s *Store) Attach(ctx context.Context, sessionID string) (*protocol.SessionSnapshot, error) {
	var snapshot protocol.SessionSnapshot
	params := protocol.SessionAttachParams{SessionID: sessionID, RequireActive: false}
	if err := s.conn.CallInto(ctx, protocol.MethodSessionAttach, params, &snapshot); err != nil {
		return nil, err
	}
	s.setCurrent(snapshot.Session)
	return &snapshot, nil
}

// Create 新建会话并 attach；cwd 必填。
func (s *Store) Create(ctx context.Context, cwd, title string) (*protocol.SessionSnapshot, error) {
	var snapshot protocol.SessionSnapshot
	params := protocol.SessionCreateParams{CWD: cwd, Title: title}
	if err := s.conn.CallInto(ctx, protocol.MethodSessionCreate, params, &snapshot); err != nil {
		return nil, err
	}
	if snapshot.Session.ID == "" {
		return nil, fmt.Errorf("session.create did not return a session ID")
	}
	s.setCurrent(snapshot.Session)
	return &snapshot, nil
}

func (s *Store) setCurrent(info protocol.SessionInfo) {
	s.mu.Lock()
	s.current = &info
	s.currentID = info.ID
	s.sessions[info.ID] = info
	s.mu.Unlock()
	s.notifyChange()
}

// Detach 离开当前会话，保持 transport 连接。
func (s *Store) Detach(ctx context.Context) error {
	s.mu.RLock()
	id := s.currentID
	s.mu.RUnlock()
	if id == "" {
		return nil
	}
	params := protocol.SessionDetachParams{SessionID: id}
	if _, err := s.conn.Call(ctx, protocol.MethodSessionDetach, params); err != nil {
		return err
	}
	s.mu.Lock()
	s.current = nil
	s.currentID = ""
	s.mu.Unlock()
	s.notifyChange()
	return nil
}

// Delete 删除一个非当前会话。
//
// 协议约束：不能删除当前 attached 的会话，必须是 idle、无人 attached。
// 调用方负责先 Detach 再 Delete；这里只做错误透传。
func (s *Store) Delete(ctx context.Context, sessionID string) error {
	var result protocol.SessionDeleteResult
	params := protocol.SessionDeleteParams{SessionID: sessionID}
	if err := s.conn.CallInto(ctx, protocol.MethodSessionDelete, params, &result); err != nil {
		return err
	}
	if !result.Deleted {
		return fmt.Errorf("runtime did not confirm session deletion")
	}
	s.mu.Lock()
	delete(s.sessions, sessionID)
	s.mu.Unlock()
	s.notifyChange()
	return nil
}

// Rename 更新会话标题。
func (s *Store) Rename(ctx context.Context, sessionID, title string) error {
	params := protocol.SessionUpdateParams{SessionID: sessionID, Title: &title}
	if _, err := s.conn.Call(ctx, protocol.MethodSessionUpdate, params); err != nil {
		return err
	}
	return nil
}

// SetModel 更新当前会话模型；协议要求会话 idle。发送消息前必须确认模型已生效。
func (s *Store) SetModel(ctx context.Context, sessionID, modelRef string) error {
	before := s.Current()
	if before == nil || before.ID != sessionID {
		return fmt.Errorf("session is no longer attached")
	}
	if before.Status != protocol.SessionStatusIdle {
		return fmt.Errorf("session is not idle")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	params := protocol.SessionUpdateParams{SessionID: sessionID, ModelRef: &modelRef}
	// 修改模型只消费权威会话元数据，不解码返回中的聊天正文。
	var result struct {
		Session protocol.SessionInfo `json:"session"`
	}
	if err := s.conn.CallInto(ctx, protocol.MethodSessionUpdate, params, &result); err != nil {
		return err
	}
	if result.Session.ID != sessionID {
		return fmt.Errorf("session.update did not return the attached session")
	}

	s.mu.Lock()
	// 在途的 session.updated 可能比结果更新；不要用响应复写已收到的元数据。
	// Runtime 正常会先推送新模型，也允许只有响应。两者都不能用请求值冒充确认。
	useResult := s.current == before
	if useResult {
		s.mergeLocked(result.Session)
	}
	confirmed := s.current != nil && s.currentID == sessionID && s.current.ModelRef == modelRef
	s.mu.Unlock()
	if useResult {
		s.notifyChange()
	}
	if !confirmed {
		return fmt.Errorf("runtime did not confirm the requested session model")
	}
	return nil
}

// Compact 触发一次手动上下文压缩，返回 compact_id。
//
// 只做准入并快速返回；结果通过 session.compact_state 通知下发。
func (s *Store) Compact(ctx context.Context) (string, error) {
	var result protocol.CompactAccepted
	if err := s.conn.CallInto(ctx, protocol.MethodSessionCompact, nil, &result); err != nil {
		return "", err
	}
	return result.CompactID, nil
}

// RecentID 返回最近活动的会话 ID，用于启动时恢复上次会话。
//
// 优先 last_attached_at，其次 updated_at；跳过 running 的会话，避免抢占
// 其它客户端正在运行的 run。
func (s *Store) RecentID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var (
		bestID   string
		bestTime string
	)
	for id, info := range s.sessions {
		if info.Status != protocol.SessionStatusIdle {
			continue
		}
		at := info.LastAttachedAt
		if at == "" {
			at = info.UpdatedAt
		}
		if at == "" {
			continue
		}
		if bestID == "" || at > bestTime {
			bestID, bestTime = id, at
		}
	}
	return bestID
}

// DefaultCWD 返回新建会话的默认工作目录。
//
// 用户心智模型里没有 cwd 概念：默认放在用户目录，需要时在新建会话时另选。
func DefaultCWD() string {
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return home
	}
	return "."
}
