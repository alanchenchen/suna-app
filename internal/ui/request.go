package ui

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"
)

// requestTimeout 是 UI 触发的一次协议请求的超时。
//
// UI 上的操作都必须有界：用户可能在没有网络或 Runtime 卡住时点击，
// 不能无限等待。
const requestTimeout = 30 * time.Second

// requestContext 是一次带超时的请求上下文。
type requestContext struct {
	ctx    context.Context
	cancel context.CancelFunc
}

// contextWithTimeout 创建带超时的请求上下文。
func contextWithTimeout() requestContext {
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	return requestContext{ctx: ctx, cancel: cancel}
}

// msgSeq 为客户端消息生成进程内唯一 ID，用于本地渲染与幂等关联。
var msgSeq atomic.Uint64

// newClientMsgID 生成 client_msg_id。
func newClientMsgID() string {
	return fmt.Sprintf("app-%d", msgSeq.Add(1))
}

// openSettings 打开设置窗口；由入口层注入实际实现。
var openSettings = func() {}

// SetOpenSettings 由入口层注入设置窗口的打开逻辑。
func SetOpenSettings(fn func()) {
	if fn != nil {
		openSettings = fn
	}
}
