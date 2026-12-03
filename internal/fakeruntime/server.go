// Package fakeruntime 提供一个离线的公开协议服务器，用于端到端测试
// App 与 UI 的完整流程。
//
// 它只实现公开 protocol（docs/tcp-client.md），不依赖真实 Runtime、
// 网络或凭据。测试通过它驱动：握手 → 会话 → 发消息 → 事件流。
package fakeruntime

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"slices"
	"sync"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Server 是一个最小的公开协议服务器。
type Server struct {
	listener net.Listener

	mu     sync.Mutex
	closed bool
	// conns 按连接记录当前 attachment；空 ID 表示未 attach。
	conns       map[net.Conn]string
	connChanged chan struct{}
	sessions    []SessionInfo
	nextSession int
	// messages 记录收到的 sendMessage 文本，供断言。
	messages []string
	// calls 记录收到的所有 method 名，供断言调用序列。
	calls []string
	// failMethods 是应当返回错误的 method。
	failMethods map[string]string
	failNext    map[string]string
	// history 是每个 session 的历史消息，供 attach 返回。
	history map[string][]map[string]any

	config          protocol.ConfigParams
	omitConfigGet   bool
	configDuringGet *protocol.ConfigParams
}

// SessionInfo 是会话条目的最小投影。
type SessionInfo struct {
	ID           string `json:"id"`
	Title        string `json:"title,omitempty"`
	CWD          string `json:"cwd"`
	Status       string `json:"status"`
	ClientCount  int    `json:"client_count"`
	MessageCount int    `json:"message_count"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

// New 启动一个 fake Runtime 并返回它；测试结束时自动关闭。
func New(t *testing.T) *Server {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{
		listener: listener, conns: make(map[net.Conn]string), connChanged: make(chan struct{}),
		failMethods: map[string]string{}, failNext: map[string]string{}, history: map[string][]map[string]any{},
		// 模拟已配置、可创建会话的 Runtime；空配置由测试显式设置。
		config: protocol.ConfigParams{
			Models:      []protocol.ConfigModel{{Provider: "example-provider", Model: "example-model"}},
			ActiveModel: "example-provider/example-model",
			Locale:      "zh-Hans", Theme: "default", GuardMode: "smart",
		},
	}
	go s.serve()
	t.Cleanup(s.Close)
	return s
}

// Endpoint 返回可连接的地址。
func (s *Server) Endpoint() string { return s.listener.Addr().String() }

// Close 关闭服务器与所有连接。
func (s *Server) Close() {
	_ = s.listener.Close()
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.DisconnectClients()
}

// DisconnectClients 模拟 transport 断开，但保留 listener 和 Runtime 会话。
func (s *Server) DisconnectClients() {
	for _, conn := range s.connections() {
		_ = conn.Close()
	}
}

func (s *Server) connections() []net.Conn {
	s.mu.Lock()
	defer s.mu.Unlock()
	conns := make([]net.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	return conns
}

// WaitForConnCount 等待连接数变化，不依赖轮询或固定 sleep。
func (s *Server) WaitForConnCount(ctx context.Context, want int) error {
	for {
		s.mu.Lock()
		count, changed := len(s.conns), s.connChanged
		s.mu.Unlock()
		if count == want {
			return nil
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return fmt.Errorf("connections = %d, want %d: %w", count, want, ctx.Err())
		}
	}
}

func (s *Server) signalConnChangeLocked() {
	close(s.connChanged)
	s.connChanged = make(chan struct{})
}

// Messages 返回收到的 sendMessage 文本。
func (s *Server) Messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.messages...)
}

// Push 推送一条通知给所有连接。
func (s *Server) Push(method string, params any) {
	for _, conn := range s.connections() {
		s.writeNotification(conn, method, params)
	}
}

// SetSessionStatus 修改会话状态并广播 session.updated。
func (s *Server) SetSessionStatus(id, status string) {
	s.mu.Lock()
	var updated SessionInfo
	for i := range s.sessions {
		if s.sessions[i].ID == id {
			s.sessions[i].Status = status
			updated = s.sessions[i]
		}
	}
	s.mu.Unlock()
	if updated.ID != "" {
		s.Push("session.updated", map[string]any{"session": updated})
	}
}

func (s *Server) serve() {
	for {
		conn, err := s.listener.Accept()
		if err != nil {
			return
		}
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			_ = conn.Close()
			return
		}
		s.conns[conn] = ""
		s.signalConnChangeLocked()
		s.mu.Unlock()
		go s.handle(conn)
	}
}

func (s *Server) handle(conn net.Conn) {
	defer func() {
		_ = conn.Close()
		s.mu.Lock()
		s.attachLocked(conn, "")
		delete(s.conns, conn)
		s.signalConnChangeLocked()
		s.mu.Unlock()
	}()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)

	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return
		}
		var request struct {
			ID     int64           `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.Unmarshal(line, &request); err != nil {
			return
		}

		result, rpcErr := s.dispatch(conn, request.Method, request.Params)
		payload := map[string]any{"jsonrpc": "2.0", "id": request.ID}
		if rpcErr != nil {
			payload["error"] = rpcErr
		} else {
			payload["result"] = result
		}
		data, err := json.Marshal(payload)
		if err != nil {
			return
		}
		if _, err := writer.Write(append(data, '\n')); err != nil {
			return
		}
		if err := writer.Flush(); err != nil {
			return
		}
	}
}

// rpcError 是 JSON-RPC 错误。
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (s *Server) dispatch(conn net.Conn, method string, params json.RawMessage) (any, *rpcError) {
	s.mu.Lock()
	s.calls = append(s.calls, method)
	failMessage, shouldFail := s.failMethods[method]
	if once, ok := s.failNext[method]; ok {
		failMessage, shouldFail = once, true
		delete(s.failNext, method)
	}
	s.mu.Unlock()
	if shouldFail {
		return nil, &rpcError{Code: -32603, Message: failMessage}
	}

	switch method {
	case "runtime.hello":
		methods := []string{
			"session.list", "session.create", "session.attach",
			"session.detach", "session.update", "session.delete",
			"session.compact",
			"agent.sendMessage", "agent.steer", "agent.steerRemove",
			"agent.cancel", "agent.resumeRun",
			"agent.askReply", "agent.guardReply",
			protocol.MethodConfigGet, "config.set", "config.discoverModels",
			"daemon.status", "memory.list", "memory.delete",
			"skill.list", "skill.set", "mcp.list", "mcp.toggle",
		}
		s.mu.Lock()
		if s.omitConfigGet {
			methods = slices.DeleteFunc(methods, func(method string) bool { return method == protocol.MethodConfigGet })
		}
		s.mu.Unlock()
		return map[string]any{
			"runtime_version": "v0.0.0-fake",
			"transport":       "tcp",
			"catalog": map[string]any{
				"methods": methods,
				"notifications": []string{
					"agent.delta", "agent.run", "agent.steering", "agent.usage",
					"agent.tool_start", "agent.tool_guard", "agent.tool_end",
					"agent.ask_user", "agent.guard_confirm",
					"agent.interaction_resolved", "session.user_message",
					"session.updated", "session.compact_state",
					"config.state", "config.models_result",
					"memory.state", "mcp.updated",
				},
				"features": []string{},
			},
			"content_sources": map[string]bool{"text": true, "image_path": true, "image_url": true},
			"limits":          map[string]int{"max_tool_result_bytes": 16384},
		}, nil

	case "session.list":
		s.mu.Lock()
		list := append([]SessionInfo(nil), s.sessions...)
		s.mu.Unlock()
		return map[string]any{"sessions": list}, nil

	case "session.create":
		var p struct {
			CWD   string `json:"cwd"`
			Title string `json:"title"`
		}
		_ = json.Unmarshal(params, &p)
		s.mu.Lock()
		s.nextSession++
		info := SessionInfo{
			ID:        fmt.Sprintf("session-%d", s.nextSession),
			Title:     p.Title,
			CWD:       p.CWD,
			Status:    "idle",
			CreatedAt: "2026-01-01T00:00:00Z",
			UpdatedAt: "2026-01-01T00:00:00Z",
		}
		s.sessions = append(s.sessions, info)
		s.attachLocked(conn, info.ID)
		info = s.sessions[len(s.sessions)-1]
		s.mu.Unlock()
		return snapshot(info), nil

	case "session.attach":
		var p struct {
			SessionID string `json:"session_id"`
		}
		_ = json.Unmarshal(params, &p)
		s.mu.Lock()
		defer s.mu.Unlock()
		for i := range s.sessions {
			if s.sessions[i].ID == p.SessionID {
				// 同 Runtime：仅目标可 attach 时，原子更换本连接的会话。
				s.attachLocked(conn, p.SessionID)
				return snapshotWithMessages(s.sessions[i], s.history[p.SessionID]), nil
			}
		}
		return nil, &rpcError{Code: -32602, Message: "session not found"}

	case "session.detach":
		s.mu.Lock()
		s.attachLocked(conn, "")
		s.mu.Unlock()
		return map[string]any{}, nil

	case "session.update":
		var p struct {
			SessionID string  `json:"session_id"`
			Title     *string `json:"title"`
		}
		_ = json.Unmarshal(params, &p)
		s.mu.Lock()
		for i := range s.sessions {
			if s.sessions[i].ID == p.SessionID && p.Title != nil {
				s.sessions[i].Title = *p.Title
			}
		}
		s.mu.Unlock()
		return map[string]any{}, nil

	case "session.delete":
		var p struct {
			SessionID string `json:"session_id"`
		}
		_ = json.Unmarshal(params, &p)
		s.mu.Lock()
		kept := s.sessions[:0]
		for _, item := range s.sessions {
			if item.ID != p.SessionID {
				kept = append(kept, item)
			}
		}
		s.sessions = kept
		s.mu.Unlock()
		return map[string]any{"deleted": true}, nil

	case "session.compact":
		return map[string]any{"compact_id": "compact-1"}, nil

	case "agent.sendMessage":
		var p struct {
			Parts []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"parts"`
		}
		_ = json.Unmarshal(params, &p)
		text := ""
		for _, part := range p.Parts {
			if part.Type == "text" {
				text += part.Text
			}
		}
		s.mu.Lock()
		s.messages = append(s.messages, text)
		s.mu.Unlock()
		return map[string]any{}, nil

	case "agent.steer", "agent.steerRemove", "agent.cancel", "agent.resumeRun",
		"agent.askReply", "agent.guardReply", "config.set", "skill.set",
		"mcp.toggle", "memory.clear":
		return map[string]any{}, nil

	case protocol.MethodConfigGet:
		s.mu.Lock()
		if s.omitConfigGet {
			s.mu.Unlock()
			break
		}
		config, push := s.config, s.configDuringGet
		if push != nil {
			s.config, s.configDuringGet = *push, nil
		}
		s.mu.Unlock()
		if push != nil {
			s.Push(protocol.NotifyConfigState, push)
		}
		return config, nil

	case "config.discoverModels":
		return map[string]any{"status": "processing"}, nil

	case "memory.list":
		return map[string]any{"memories": []any{}}, nil

	case "memory.delete":
		return map[string]any{"deleted": true}, nil

	case "skill.list":
		return map[string]any{"skills": []any{}}, nil

	case "mcp.list":
		return map[string]any{"servers": []any{}}, nil

	case "daemon.status":
		return map[string]any{"state": "ready", "pid": 1}, nil
	}
	return nil, &rpcError{Code: -32601, Message: "method not found"}
}

// attachLocked 在同一把锁下更新原会话和目标会话的客户端数。
func (s *Server) attachLocked(conn net.Conn, id string) {
	old := s.conns[conn]
	if old == id {
		return
	}
	for i := range s.sessions {
		switch s.sessions[i].ID {
		case old:
			s.sessions[i].ClientCount--
		case id:
			s.sessions[i].ClientCount++
		}
	}
	s.conns[conn] = id
}

// snapshot 构造 SessionSnapshot。
func snapshot(info SessionInfo) map[string]any {
	return map[string]any{"session": info, "messages": []any{}}
}

func (s *Server) writeNotification(conn net.Conn, method string, params any) {
	payload := map[string]any{"jsonrpc": "2.0", "method": method, "params": params}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_, _ = conn.Write(append(data, '\n'))
}

// Calls 返回收到的 method 调用序列，供断言协议流程。
func (s *Server) Calls() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// FailMethod 让指定 method 返回错误，用于测试失败路径。
func (s *Server) FailMethod(method, message string) {
	s.mu.Lock()
	s.failMethods[method] = message
	s.mu.Unlock()
}

// FailNext 让指定 method 的下一次调用返回错误，之后恢复正常。
func (s *Server) FailNext(method, message string) {
	s.mu.Lock()
	s.failNext[method] = message
	s.mu.Unlock()
}

// ClearFailures 清除所有失败注入。
func (s *Server) ClearFailures() {
	s.mu.Lock()
	clear(s.failMethods)
	clear(s.failNext)
	s.mu.Unlock()
}

// SetConfig 设置下一次 config.get 的快照，不向客户端推送。
func (s *Server) SetConfig(config protocol.ConfigParams) {
	s.mu.Lock()
	s.config = config
	s.mu.Unlock()
}

// OmitConfigGet 模拟 catalog 未声明 config.get；只影响后续握手和请求。
func (s *Server) OmitConfigGet() {
	s.mu.Lock()
	s.omitConfigGet = true
	s.mu.Unlock()
}

// PushConfigDuringNextGet 先捕获旧响应，再推送新配置，确定性地复现请求在途时的更新。
func (s *Server) PushConfigDuringNextGet(config protocol.ConfigParams) {
	s.mu.Lock()
	s.configDuringGet = &config
	s.mu.Unlock()
}

// SetHistory 设置某个会话的历史消息，attach 时返回。
//
// 每条消息用公开协议的 SnapshotMessage 形状（role/content/kind）。
func (s *Server) SetHistory(sessionID string, messages []map[string]any) {
	s.mu.Lock()
	s.history[sessionID] = messages
	s.mu.Unlock()
}

// Sessions 返回当前会话列表。
func (s *Server) Sessions() []SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]SessionInfo(nil), s.sessions...)
}

// ConnCount 返回当前连接数。
func (s *Server) ConnCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.conns)
}

// snapshotWithMessages 构造带历史消息的 SessionSnapshot。
func snapshotWithMessages(info SessionInfo, messages []map[string]any) map[string]any {
	if messages == nil {
		messages = []map[string]any{}
	}
	return map[string]any{"session": info, "messages": messages}
}
