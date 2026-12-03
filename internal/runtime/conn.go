package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// maxFrameBytes 限制单条 NDJSON frame，防止异常消息撑爆内存。
const maxFrameBytes = 8 << 20

const (
	dialTimeout  = 10 * time.Second
	helloTimeout = 10 * time.Second
)

// Conn 是一条到 Runtime 的公开 TCP 连接。
//
// 并发模型：一个读 goroutine 独占 socket 读取并按 id 分发 response、按 method
// 分发 notification；写由 request 调用方加锁完成。response 与 notification
// 之间没有顺序保证，调用方必须按 id 匹配、按 method 路由，不得依赖先后。
type Conn struct {
	socket net.Conn
	writer *bufio.Writer
	writeM sync.Mutex

	// nextID 是下一个 request id；Runtime 只接受整数 id。
	nextID  int64
	nextIDM sync.Mutex

	// pending 按 id 保存等待中的 request；response 到达时投递。
	pendingM sync.Mutex
	pending  map[int64]chan protocol.Response

	// notifications 由 OnNotification 注册的回调消费。
	notifyM sync.RWMutex
	notify  func(protocol.Notification)

	// closed 在连接结束时关闭，用于让等待中的 request 与读循环退出。
	closed   chan struct{}
	closeM   sync.Mutex
	closeErr error
}

// Dial 建立 TCP 连接并完成 runtime.hello 握手。
//
// 握手是协议要求：第一条 request 必须是 runtime.hello，未握手就调用其它
// method 会收到 handshake_required 错误。
func Dial(ctx context.Context, endpoint, clientName, clientVersion string) (*Conn, protocol.HelloResult, error) {
	dialer := net.Dialer{Timeout: dialTimeout}
	socket, err := dialer.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return nil, protocol.HelloResult{}, &Error{Kind: ErrUnavailable, Err: fmt.Errorf("connect runtime: %w", err)}
	}

	conn := &Conn{
		socket:  socket,
		writer:  bufio.NewWriter(socket),
		pending: make(map[int64]chan protocol.Response),
		closed:  make(chan struct{}),
	}

	// 握手和后续读循环共用 reader，保留 hello 后同一次读取中已缓冲的 frame。
	reader := bufio.NewReader(socket)
	hello, err := conn.handshake(ctx, reader, clientName, clientVersion)
	if err != nil {
		_ = conn.Close()
		return nil, protocol.HelloResult{}, err
	}
	go conn.readLoop(reader)
	return conn, hello, nil
}

// handshake 在启动读循环之前同步完成 runtime.hello。
//
// 这样 hello 的 response 不会被读循环与 pending 机制重复消费，且能在
// 建立连接阶段就完成 capability 校验。
func (c *Conn) handshake(ctx context.Context, reader *bufio.Reader, clientName, clientVersion string) (protocol.HelloResult, error) {
	ctx, cancel := context.WithTimeout(ctx, helloTimeout)
	defer cancel()
	deadline, _ := ctx.Deadline()
	if err := c.socket.SetDeadline(deadline); err != nil {
		return protocol.HelloResult{}, helloIOError(ctx, "set deadline", err)
	}
	// 即使调用方提前取消且期限未到，也立即打断 hello 的读写阻塞。
	// 成功移交连接前必须注销回调，之后不能再由调用方 context 关闭 socket。
	stop := context.AfterFunc(ctx, func() { _ = c.Close() })
	defer stop()

	params := map[string]any{
		"client": map[string]string{
			"name":    clientName,
			"version": clientVersion,
			"type":    "desktop",
		},
	}
	request := protocol.Request{
		JSONRPC: "2.0",
		ID:      1,
		Method:  protocol.MethodRuntimeHello,
		Params:  params,
	}
	c.nextID = 2

	if err := c.writeRequest(request); err != nil {
		return protocol.HelloResult{}, helloIOError(ctx, "write", err)
	}
	line, err := readFrame(reader, maxFrameBytes)
	if err != nil {
		return protocol.HelloResult{}, helloIOError(ctx, "read", err)
	}
	var response protocol.Response
	if err := json.Unmarshal(line, &response); err != nil {
		return protocol.HelloResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned an invalid handshake")}
	}
	if response.ID != request.ID {
		return protocol.HelloResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned an unexpected handshake")}
	}
	if response.Error != nil {
		return protocol.HelloResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime rejected the handshake: %s", response.Error.Message)}
	}

	var hello protocol.HelloResult
	if err := json.Unmarshal(response.Result, &hello); err != nil {
		return protocol.HelloResult{}, &Error{Kind: ErrIncompatible, Err: fmt.Errorf("runtime returned an invalid capability catalog")}
	}
	// 以 catalog 声明的方法集为准，缺失任一必需方法即判定不兼容。
	for _, method := range protocol.RequiredMethods {
		if !hello.Catalog.HasMethod(method) {
			return protocol.HelloResult{}, &Error{
				Kind: ErrIncompatible,
				Err:  fmt.Errorf("runtime does not support %s", method),
			}
		}
	}
	if !stop() || ctx.Err() != nil {
		return protocol.HelloResult{}, helloIOError(ctx, "finish", ctx.Err())
	}
	if err := c.socket.SetDeadline(time.Time{}); err != nil {
		return protocol.HelloResult{}, helloIOError(ctx, "clear deadline", err)
	}
	return hello, nil
}

func helloIOError(ctx context.Context, operation string, err error) error {
	if ctx.Err() != nil {
		err = ctx.Err()
	} else if errors.Is(err, os.ErrDeadlineExceeded) {
		// socket 和 context 使用同一期限，socket 可能先返回超时。
		err = context.DeadlineExceeded
	}
	return &Error{Kind: ErrUnavailable, Err: fmt.Errorf("%s runtime handshake: %w", operation, err)}
}

// OnNotification 注册 notification 回调；必须在 Dial 之后、业务请求之前设置。
// 回调在读 goroutine 上串行执行，不得阻塞。
func (c *Conn) OnNotification(fn func(protocol.Notification)) {
	c.notifyM.Lock()
	c.notify = fn
	c.notifyM.Unlock()
}

// Call 发起一次 request 并等待对应 id 的 response。
//
// params 为 nil 时传空对象，符合协议建议；result 由调用方按 method 解码。
func (c *Conn) Call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	if params == nil {
		params = struct{}{}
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

	request := protocol.Request{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	if err := c.writeRequest(request); err != nil {
		return nil, &Error{Kind: ErrUnavailable, Err: fmt.Errorf("send %s: %w", method, err)}
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.closed:
		return nil, c.closeError()
	case response := <-reply:
		if response.Error != nil {
			return nil, response.Error
		}
		return response.Result, nil
	}
}

// CallInto 发起 request 并把 result 解码到 out。
func (c *Conn) CallInto(ctx context.Context, method string, params, out any) error {
	raw, err := c.Call(ctx, method, params)
	if err != nil {
		return err
	}
	if out == nil || len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return &Error{Kind: ErrIncompatible, Err: fmt.Errorf("decode %s result: %w", method, err)}
	}
	return nil
}

// Close 关闭连接；重复调用安全。
func (c *Conn) Close() error {
	c.closeM.Lock()
	if c.closeErr != nil {
		c.closeM.Unlock()
		return c.closeErr
	}
	c.closeErr = fmt.Errorf("runtime connection closed")
	close(c.closed)
	c.closeM.Unlock()
	return c.socket.Close()
}

func (c *Conn) closeError() error {
	c.closeM.Lock()
	err := c.closeErr
	c.closeM.Unlock()
	if err == nil {
		err = fmt.Errorf("runtime connection closed")
	}
	return &Error{Kind: ErrUnavailable, Err: err}
}

func (c *Conn) allocID() int64 {
	c.nextIDM.Lock()
	id := c.nextID
	c.nextID++
	c.nextIDM.Unlock()
	return id
}

func (c *Conn) writeRequest(request protocol.Request) error {
	payload, err := json.Marshal(request)
	if err != nil {
		return err
	}
	c.writeM.Lock()
	defer c.writeM.Unlock()
	if _, err := c.writer.Write(payload); err != nil {
		return err
	}
	if err := c.writer.WriteByte('\n'); err != nil {
		return err
	}
	return c.writer.Flush()
}

// readLoop 独占 socket 读取，直到连接关闭。
//
// 单 goroutine 读取保证 framing 完整；response 按 id 投递，notification 交给
// 注册的回调，两者独立分发。
func (c *Conn) readLoop(reader *bufio.Reader) {
	for {
		line, err := readFrame(reader, maxFrameBytes)
		if err != nil {
			_ = c.Close()
			return
		}
		c.dispatch(line)
	}
}

func (c *Conn) dispatch(line []byte) {
	// 先按 response 解析：有 id 的消息是 response。
	var head struct {
		ID     *int64             `json:"id"`
		Method string             `json:"method"`
		Result json.RawMessage    `json:"result"`
		Error  *protocol.RPCError `json:"error"`
	}
	if err := json.Unmarshal(line, &head); err != nil {
		return
	}
	if head.ID != nil {
		c.deliverResponse(protocol.Response{
			ID:     *head.ID,
			Result: head.Result,
			Error:  head.Error,
		})
		return
	}
	if head.Method == "" {
		return
	}
	var notification protocol.Notification
	if err := json.Unmarshal(line, &notification); err != nil {
		return
	}
	c.notifyM.RLock()
	fn := c.notify
	c.notifyM.RUnlock()
	if fn != nil {
		fn(notification)
	}
}

func (c *Conn) deliverResponse(response protocol.Response) {
	c.pendingM.Lock()
	reply := c.pending[response.ID]
	c.pendingM.Unlock()
	if reply == nil {
		return
	}
	select {
	case reply <- response:
	default:
	}
}

// Closed 返回一个在连接关闭时关闭的 channel。
//
// 供上层监听断线并触发重连；channel 只关闭一次，可安全被多个 goroutine 等待。
func (c *Conn) Closed() <-chan struct{} { return c.closed }
