package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// ErrConnectionBusy 表示 App 连接上还有请求，不能安全断开以等待进程退出。
var ErrConnectionBusy = errors.New("runtime connection has pending requests")

// QuiesceForProcessExit 独占 socket 写入，只有没有本地在途请求且 check
// 确认 Runtime 空闲才断开。check 只能通过传入的 call 发同步只读 RPC。
// 这同时覆盖绕开 App operation gate 的 Controller 和设置请求。
func (c *Conn) QuiesceForProcessExit(ctx context.Context, check func(call func(string, any, any) error) error) error {
	if !c.writeM.TryLock() {
		return ErrConnectionBusy
	}
	defer c.writeM.Unlock()
	c.pendingM.Lock()
	pending := len(c.pending)
	c.pendingM.Unlock()
	if pending != 0 {
		return ErrConnectionBusy
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	deadline, ok := ctx.Deadline()
	if !ok {
		return errors.New("runtime quiescence check requires a deadline")
	}
	if err := c.socket.SetWriteDeadline(deadline); err != nil {
		return err
	}
	defer func() {
		select {
		case <-c.closed:
		default:
			if err := c.socket.SetWriteDeadline(time.Time{}); err != nil {
				_ = c.Close()
			}
		}
	}()
	call := func(method string, params, out any) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		id := c.allocID()
		reply := make(chan protocol.Response, 1)
		c.pendingM.Lock()
		c.pending[id] = reply
		c.pendingM.Unlock()
		defer func() {
			c.pendingM.Lock()
			delete(c.pending, id)
			c.pendingM.Unlock()
		}()
		payload, err := json.Marshal(protocol.Request{JSONRPC: "2.0", ID: id, Method: method, Params: params})
		if err != nil {
			return err
		}
		if _, err := c.writer.Write(append(payload, '\n')); err != nil {
			_ = c.Close()
			return err
		}
		if err := c.writer.Flush(); err != nil {
			_ = c.Close()
			return err
		}
		return c.processExitReply(ctx, reply, out)
	}
	if err := check(call); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return c.Close()
}

func (c *Conn) processExitReply(ctx context.Context, reply <-chan protocol.Response, out any) error {
	select {
	case response := <-reply:
		if response.Error != nil {
			return response.Error
		}
		return json.Unmarshal(response.Result, out)
	case <-ctx.Done():
		return ctx.Err()
	case <-c.closed:
		return c.closeError()
	}
}
