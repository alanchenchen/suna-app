package timeline

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

// Controller 把 UI 操作翻译成 agent.* 请求。
//
// 它只负责发送与本地状态同步，不解释业务语义；run 的真实状态仍以
// Runtime 的 agent.run notification 为准。
type Controller struct {
	conn         *runtime.Conn
	timeline     *Timeline
	resumeTarget atomic.Pointer[Run]
}

// NewController 创建控制器。
func NewController(conn *runtime.Conn, tl *Timeline) *Controller {
	return &Controller{conn: conn, timeline: tl}
}

// Send 发送一条用户消息。
//
// parts 是完整输入载体：纯文本也必须作为 text part 传入，图片作为 image part。
// Runtime 不向发送者回显用户消息，且可能在 response 前发出回复 delta。
func (c *Controller) Send(ctx context.Context, clientMsgID string, parts []protocol.MessagePart) error {
	if len(parts) == 0 {
		return fmt.Errorf("message is empty")
	}
	return c.timeline.sendUserMessage(clientMsgID, parts, func() error {
		params := protocol.SendMessageParams{ClientMsgID: clientMsgID, Parts: parts}
		_, err := c.conn.Call(ctx, protocol.MethodAgentSendMessage, params)
		return err
	})
}

func (t *Timeline) sendUserMessage(id string, parts []protocol.MessagePart, send func() error) error {
	entry := liveUserEntry(parts)
	entry.ID = id
	t.mu.RLock()
	sessionID, index := t.sessionID, len(t.entries)
	t.mu.RUnlock()
	if err := send(); err != nil {
		return err
	}
	t.mu.Lock()
	if t.sessionID == sessionID && t.entry(id) == nil {
		// 按发送位置插入，不把已先到的回复移到问题前，也不关闭该回复的流。
		t.insertUser(index, entry)
	}
	t.mu.Unlock()
	t.Flush()
	return nil
}

// Steer 在当前 run 中排队一条消息；消息在下一安全边界进入同一 run。
func (c *Controller) Steer(ctx context.Context, runID, clientMsgID, text string) error {
	parts := []protocol.MessagePart{{Type: "text", Text: text}}
	params := protocol.SteerParams{RunID: runID, ClientMsgID: clientMsgID, Parts: parts}
	_, err := c.conn.Call(ctx, protocol.MethodAgentSteer, params)
	return err
}

// SteerRemove 按 ID 撤回一条尚未应用的运行中消息。
func (c *Controller) SteerRemove(ctx context.Context, runID, id string) error {
	params := protocol.SteerRemoveParams{RunID: runID, ID: id}
	_, err := c.conn.Call(ctx, protocol.MethodAgentSteerRemove, params)
	return err
}

// Cancel 取消当前 run。
func (c *Controller) Cancel(ctx context.Context, runID string) error {
	params := protocol.CancelParams{RunID: runID}
	_, err := c.conn.Call(ctx, protocol.MethodAgentCancel, params)
	return err
}

// ResumePending 只对同一份失败状态保留等待；RPC 应答不代表新 run 已经到达。
func (c *Controller) ResumePending(run *Run) bool {
	pending := c.resumeTarget.Load()
	if pending == nil {
		return false
	}
	if c.timeline.Run() != pending {
		c.resumeTarget.CompareAndSwap(pending, nil)
		return false
	}
	return run == pending
}

// Resume 继续当前附着会话的未完成 turn。旧 run 仅用于本地校验，不上 wire。
func (c *Controller) Resume(ctx context.Context, sessionID string, failed *Run) error {
	t := c.timeline
	t.mu.Lock()
	if ctx.Err() != nil || sessionID == "" || t.sessionID != sessionID || failed == nil ||
		t.run != failed || failed.State != protocol.AgentRunFailed || !failed.ResumeAvailable || t.interaction != nil {
		t.mu.Unlock()
		return fmt.Errorf("resume target is no longer available")
	}
	if c.resumeTarget.Swap(failed) == failed {
		t.mu.Unlock()
		return fmt.Errorf("resume already pending")
	}
	notify := t.onChange
	t.mu.Unlock()
	if notify != nil {
		notify()
	}
	// v0.32.3 根据连接附着的会话定位 turn，TUI 同样不传参数。
	// 不在 I/O 期间持锁：新 run 的通知可能先于响应到达。
	_, err := c.conn.Call(ctx, protocol.MethodAgentResumeRun, nil)
	if err != nil {
		c.resumeTarget.CompareAndSwap(failed, nil)
	}
	return err
}

// ReplyAsk 回复 agent.ask_user。
func (c *Controller) ReplyAsk(ctx context.Context, id, answer string) error {
	params := protocol.AskReplyParams{ID: id, Answer: answer}
	_, err := c.conn.Call(ctx, protocol.MethodAgentAskReply, params)
	return err
}

// ReplyGuard 回复 agent.guard_confirm。
func (c *Controller) ReplyGuard(ctx context.Context, id, decision string) error {
	params := protocol.GuardReplyParams{ID: id, Decision: decision}
	_, err := c.conn.Call(ctx, protocol.MethodAgentGuardReply, params)
	return err
}

// GuardDecision 是 agent.guardReply 的决策值。
// 与 Runtime internal/guard 的 Decision 枚举一致：approve / reject / confirm。
const (
	GuardApprove = "approve"
	GuardReject  = "reject"
	GuardConfirm = "confirm"
)
