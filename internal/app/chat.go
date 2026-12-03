package app

import (
	"context"
	"fmt"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

// chatState 获取同一连接的 Store 与 Timeline；调用方持有 gate，跨层变更不会
// 与重新发布连接交错。Close 仍可随时取消操作并关闭 socket。
func (a *App) chatState() (*session.Store, *timeline.Timeline, error) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.conn == nil || connectionClosed(a.conn) {
		return nil, nil, errNotConnected
	}
	return a.sessions, a.timeline, nil
}

// Restore 在首次连接后恢复最近会话；如果用户已经做出选择则不覆盖。
// 重连会在发布新连接前恢复原会话（包括正在运行的会话），而不是猜测最近会话。
func (a *App) Restore(ctx context.Context) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return err
	}
	if !a.restoreRecent {
		return nil
	}
	if err := sessions.Refresh(ctx); err != nil {
		return err
	}
	if id := sessions.RecentID(); id != "" {
		if err := attachSnapshot(ctx, sessions, tl, id); err != nil {
			return err
		}
	}
	a.restoreRecent = false
	return nil
}

// attachSnapshot 使用 Runtime 权威快照；请求失败时不动原会话或时间线。
func attachSnapshot(ctx context.Context, sessions *session.Store, tl *timeline.Timeline, id string) error {
	snapshot, err := sessions.Attach(ctx, id)
	if err != nil {
		return err
	}
	loadSnapshot(tl, snapshot)
	return nil
}

func loadSnapshot(tl *timeline.Timeline, snapshot *protocol.SessionSnapshot) {
	tl.Reset(snapshot.Session.ID)
	tl.RestoreSnapshot(snapshot)
	tl.Flush()
}

// StartChat 复用已选会话，只有第一条消息需要会话时才创建。
func (a *App) StartChat(ctx context.Context, cwd string) error { return a.createChat(ctx, cwd, true) }

// NewChat 新建一个会话并切换过去，保留原会话历史。
func (a *App) NewChat(ctx context.Context, cwd string) error { return a.createChat(ctx, cwd, false) }

func (a *App) createChat(ctx context.Context, cwd string, reuse bool) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return err
	}
	if reuse && sessions.CurrentID() != "" {
		return nil
	}
	if cwd == "" {
		cwd = session.DefaultCWD()
	}
	snapshot, err := sessions.Create(ctx, cwd, "")
	if err != nil {
		return err
	}
	a.restoreRecent = false
	loadSnapshot(tl, snapshot)
	return nil
}

// SupportsSessionModelSwitch 只依据当前连接声明的公开能力开放模型切换。
func (a *App) SupportsSessionModelSwitch() bool {
	hello := a.Hello()
	return hello != nil && hello.Catalog.HasMethod(protocol.MethodSessionUpdate)
}

// CanSwitchSessionModel 是模型菜单的显示门控；提交时还会在 gate 内重新校验。
func (a *App) CanSwitchSessionModel(id string) bool {
	sessions, tl, err := a.chatState()
	return err == nil && a.SupportsSessionModelSwitch() && chatIdle(sessions, tl, id)
}

func chatIdle(sessions *session.Store, tl *timeline.Timeline, id string) bool {
	snapshot := sessions.Current()
	return snapshot != nil && snapshot.ID == id && snapshot.Status == protocol.SessionStatusIdle &&
		!tl.Run().Active() && tl.Interaction() == nil
}

// SwitchSessionModel 只修改仍附着且空闲的目标会话，不修改 Runtime 全局默认模型。
func (a *App) SwitchSessionModel(ctx context.Context, id, modelRef string) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return err
	}
	if !a.SupportsSessionModelSwitch() {
		return fmt.Errorf("runtime does not support %s", protocol.MethodSessionUpdate)
	}
	return applyChatModel(ctx, sessions, tl, id, modelRef)
}

func applyChatModel(ctx context.Context, sessions *session.Store, tl *timeline.Timeline, id, modelRef string) error {
	if modelRef == "" {
		return fmt.Errorf("session model is required")
	}
	if !chatIdle(sessions, tl, id) {
		return fmt.Errorf("session is not attached and idle")
	}
	if sessions.Current().ModelRef == modelRef {
		return nil
	}
	return sessions.SetModel(ctx, id, modelRef)
}

// PrepareDraftChat 仅在首次发送时创建会话。公开的 session.create 没有 model_ref，
// 所以必须先创建并附着，再用 session.update 确认选择。创建成功后的失败仍返回 ID；
// 重试附着同一会话，不重复创建，也不删除可能已被其他客户端使用的会话。
func (a *App) PrepareDraftChat(ctx context.Context, attachedID, draftID, cwd, modelRef string) (string, error) {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return draftID, err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return draftID, err
	}
	if sessions.CurrentID() != attachedID {
		return draftID, fmt.Errorf("attached session changed while preparing draft")
	}
	if modelRef != "" && !a.SupportsSessionModelSwitch() {
		return draftID, fmt.Errorf("runtime does not support %s", protocol.MethodSessionUpdate)
	}
	if draftID == "" {
		if cwd == "" {
			cwd = session.DefaultCWD()
		}
		snapshot, err := sessions.Create(ctx, cwd, "")
		if err != nil {
			return "", err
		}
		draftID = snapshot.Session.ID
		loadSnapshot(tl, snapshot)
	} else if draftID != attachedID {
		if err := attachSnapshot(ctx, sessions, tl, draftID); err != nil {
			return draftID, err
		}
	}
	a.restoreRecent = false
	if modelRef != "" {
		return draftID, applyChatModel(ctx, sessions, tl, draftID, modelRef)
	}
	return draftID, nil
}

// SendChatMessage 固定发送目标，因为 agent.sendMessage 不接受 session_id；
// 在 App 的会话变更 gate 内重新核对目标和草稿所选模型，避免发送至其他会话。
func (a *App) SendChatMessage(ctx context.Context, id, modelRef, clientMsgID string, parts []protocol.MessagePart) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return err
	}
	if !chatIdle(sessions, tl, id) {
		return fmt.Errorf("session is not attached and idle")
	}
	if modelRef != "" && sessions.Current().ModelRef != modelRef {
		return fmt.Errorf("session model changed before sending")
	}
	control := a.Control()
	if control == nil {
		return errNotConnected
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return control.Send(ctx, clientMsgID, parts)
}

// SwitchChat 由 Runtime 在 attach 成功时原子更换本连接的会话；先 detach
// 会在目标不存在或 attach 失败时丢失当前归属，所以这里不能先 detach。
func (a *App) SwitchChat(ctx context.Context, sessionID string) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return err
	}
	if sessions.CurrentID() == sessionID {
		return nil
	}
	if err := attachSnapshot(ctx, sessions, tl, sessionID); err != nil {
		return err
	}
	a.restoreRecent = false
	return nil
}

// ClearChat captures the current target before waiting for the session gate.
func (a *App) ClearChat(ctx context.Context) error {
	sessions := a.Sessions()
	if sessions == nil {
		return errNotConnected
	}
	_, err := a.ClearChatTarget(ctx, sessions, sessions.CurrentID())
	return err
}

// CanClearChat 按当前快照和公开能力开放清空；提交时仍需在 gate 内复验。
func (a *App) CanClearChat(id string) bool {
	sessions, tl, err := a.chatState()
	if err != nil {
		return false
	}
	_, ok := clearableChat(sessions, tl, a.Hello(), id)
	return ok
}

func clearableChat(sessions *session.Store, tl *timeline.Timeline, hello *protocol.HelloResult, id string) (protocol.SessionInfo, bool) {
	if id == "" || hello == nil || !hello.Catalog.HasMethod(protocol.MethodSessionDetach) ||
		!hello.Catalog.HasMethod(protocol.MethodSessionDelete) || tl.Run().Active() || tl.Interaction() != nil {
		return protocol.SessionInfo{}, false
	}
	current := sessions.Current()
	if current == nil || current.ID != id || current.Status != protocol.SessionStatusIdle || current.ClientCount > 1 {
		return protocol.SessionInfo{}, false
	}
	// 无法在首发时恢复已知模型的 Runtime 不应先删原会话。
	return *current, current.ModelRef == "" || hello.Catalog.HasMethod(protocol.MethodSessionUpdate)
}

// ClearChatTarget 只清空已确认的目标；成功后将旧目录和模型交给本地草稿使用。
func (a *App) ClearChatTarget(ctx context.Context, expected *session.Store, id string) (protocol.SessionInfo, error) {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return protocol.SessionInfo{}, err
	}
	defer unlock()
	sessions, tl, err := a.chatState()
	if err != nil {
		return protocol.SessionInfo{}, err
	}
	if sessions != expected || sessions.CurrentID() != id {
		return protocol.SessionInfo{}, fmt.Errorf("session attachment changed before clearing")
	}
	if id == "" {
		return protocol.SessionInfo{}, nil
	}
	// 删除前在同一份快照上复验资格并捕获目录和模型。
	previous, ok := clearableChat(sessions, tl, a.Hello(), id)
	if !ok {
		return protocol.SessionInfo{}, fmt.Errorf("session cannot be cleared on this connection")
	}
	if err := ctx.Err(); err != nil {
		return protocol.SessionInfo{}, err
	}
	a.restoreRecent = false
	if err := sessions.Detach(ctx); err != nil {
		return protocol.SessionInfo{}, err
	}
	tl.Reset("")
	// 删除失败时仍保持未附着状态，但不套用清空成功的草稿选项。
	if err := sessions.Delete(ctx, id); err != nil {
		return protocol.SessionInfo{}, err
	}
	return previous, nil
}

// DeleteChatTarget checks the connection, selection and deletion constraints under the gate.
func (a *App) DeleteChatTarget(ctx context.Context, expected *session.Store, selectedID, id string) error {
	ctx, unlock, err := a.lockOperation(ctx)
	if err != nil {
		return err
	}
	defer unlock()
	sessions, _, err := a.chatState()
	if err != nil {
		return err
	}
	if sessions != expected || sessions.CurrentID() != selectedID || id == "" || id == selectedID {
		return fmt.Errorf("session selection changed before deletion")
	}
	info, ok := sessions.Lookup(id)
	if !ok || info.Status != protocol.SessionStatusIdle || info.ClientCount != 0 {
		return fmt.Errorf("session is not detached and idle")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return sessions.Delete(ctx, id)
}
