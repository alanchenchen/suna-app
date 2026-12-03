package runtime

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"testing"
	"time"
)

// fakeRuntime 是一个最小的公开协议服务器，用于离线验证 framing 与握手。
//
// 它只实现 runtime.hello 与一个回显 method，够验证客户端行为；
// 不依赖真实 Runtime、网络或凭据。
type fakeRuntime struct {
	listener net.Listener
	// methods 是 hello 返回的 catalog.methods。
	methods []string
}

func newFakeRuntime(t *testing.T, methods []string) *fakeRuntime {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeRuntime{listener: listener, methods: methods}
	go f.serve()
	t.Cleanup(func() { _ = listener.Close() })
	return f
}

func (f *fakeRuntime) endpoint() string { return f.listener.Addr().String() }

func (f *fakeRuntime) serve() {
	for {
		conn, err := f.listener.Accept()
		if err != nil {
			return
		}
		go f.handle(conn)
	}
}

func (f *fakeRuntime) handle(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	writer := bufio.NewWriter(conn)
	for {
		line, err := readFrame(reader, maxFrameBytes)
		if err != nil {
			return
		}
		var request struct {
			ID     int64  `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(line, &request); err != nil {
			return
		}
		var result any
		switch request.Method {
		case "runtime.hello":
			result = map[string]any{
				"runtime_version": "v0.0.0-test",
				"transport":       "tcp",
				"catalog": map[string]any{
					"methods":       f.methods,
					"notifications": []string{"agent.delta"},
					"features":      []string{},
				},
			}
		case "echo":
			result = map[string]any{"ok": true}
		default:
			_ = writeResponse(writer, request.ID, nil, &rpcError{Code: -32601, Message: "method not found"})
			continue
		}
		_ = writeResponse(writer, request.ID, result, nil)
	}
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeResponse(w *bufio.Writer, id int64, result any, err *rpcError) error {
	payload := map[string]any{"jsonrpc": "2.0", "id": id}
	if err != nil {
		payload["error"] = err
	} else {
		payload["result"] = result
	}
	data, marshalErr := json.Marshal(payload)
	if marshalErr != nil {
		return marshalErr
	}
	if err := writeFrame(w, data); err != nil {
		return err
	}
	return w.Flush()
}

// 已收到 hello 请求但不回复，以覆盖握手读期限和主动取消。
func TestDialStalledHello(t *testing.T) {
	for _, tt := range []struct {
		name string
		want error
	}{
		{"deadline", context.DeadlineExceeded},
		{"cancel", context.Canceled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			hello := make(chan struct{})
			clientClosed := make(chan struct{})
			go func() {
				socket, err := listener.Accept()
				if err != nil {
					return
				}
				defer socket.Close()
				_ = socket.SetDeadline(time.Now().Add(5 * time.Second))
				reader := bufio.NewReader(socket)
				if _, err := readFrame(reader, maxFrameBytes); err != nil {
					return
				}
				close(hello)
				if _, err := reader.ReadByte(); err != nil && !errors.Is(err, os.ErrDeadlineExceeded) {
					close(clientClosed)
				}
			}()
			var ctx context.Context
			var cancel context.CancelFunc
			if tt.want == context.DeadlineExceeded {
				ctx, cancel = context.WithTimeout(t.Context(), 300*time.Millisecond)
			} else {
				ctx, cancel = context.WithCancel(t.Context())
			}
			defer cancel()
			done := make(chan error, 1)
			go func() {
				conn, _, err := Dial(ctx, listener.Addr().String(), "test", "0")
				if conn != nil {
					_ = conn.Close()
				}
				done <- err
			}()
			select {
			case <-hello:
			case <-time.After(2 * time.Second):
				t.Fatal("did not receive hello request")
			}
			if tt.want == context.Canceled {
				cancel()
			}
			select {
			case err := <-done:
				if !errors.Is(err, tt.want) || !errors.Is(err, &Error{Kind: ErrUnavailable}) {
					t.Fatalf("Dial() = %v, want unavailable wrapping %v", err, tt.want)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("Dial did not stop during hello")
			}
			select {
			case <-clientClosed:
			case <-time.After(2 * time.Second):
				t.Fatal("failed hello left socket open")
			}
		})
	}
}

// 握手必须按 catalog 校验必需方法，缺失即判定不兼容。
func TestDialRequiresCatalogMethods(t *testing.T) {
	f := newFakeRuntime(t, []string{"session.list"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, _, err := Dial(ctx, f.endpoint(), "test", "0")
	if err == nil {
		t.Fatal("Dial() error = nil, want incompatible")
	}
	var runtimeErr *Error
	if !asRuntimeError(err, &runtimeErr) || runtimeErr.Kind != ErrIncompatible {
		t.Fatalf("Dial() error = %v, want incompatible", err)
	}
}

// 握手成功后必须能发起 method 并收到按 id 匹配的 response。
func TestCallRoundTrip(t *testing.T) {
	f := newFakeRuntime(t, []string{"session.list", "session.attach", "session.create", "agent.sendMessage"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, hello, err := Dial(ctx, f.endpoint(), "test", "0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if hello.RuntimeVersion != "v0.0.0-test" {
		t.Fatalf("RuntimeVersion = %q, want v0.0.0-test", hello.RuntimeVersion)
	}

	var result struct {
		OK bool `json:"ok"`
	}
	if err := conn.CallInto(ctx, "echo", nil, &result); err != nil {
		t.Fatal(err)
	}
	if !result.OK {
		t.Fatal("OK = false, want true")
	}
}

// 未知 method 必须返回结构化错误，连接仍可继续使用。
func TestCallUnknownMethod(t *testing.T) {
	f := newFakeRuntime(t, []string{"session.list", "session.attach", "session.create", "agent.sendMessage"})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	conn, _, err := Dial(ctx, f.endpoint(), "test", "0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	if _, err := conn.Call(ctx, "nope", nil); err == nil {
		t.Fatal("Call(nope) error = nil, want error")
	}
	// 连接不得因未知 method 而断开。
	var result struct {
		OK bool `json:"ok"`
	}
	if err := conn.CallInto(ctx, "echo", nil, &result); err != nil {
		t.Fatalf("Call(echo) after unknown method: %v", err)
	}
}

// 非 loopback endpoint 必须被拒绝，避免把本机 Agent 暴露给外部网络。
func TestParseServeResultRejectsNonLoopback(t *testing.T) {
	tests := []struct {
		name string
		in   string
		ok   bool
	}{
		{name: "loopback ipv4", in: `{"status":"ready","tcp_endpoint":"127.0.0.1:7632"}`, ok: true},
		{name: "loopback ipv6", in: `{"status":"ready","tcp_endpoint":"[::1]:7632"}`, ok: true},
		{name: "non loopback", in: `{"status":"ready","tcp_endpoint":"10.0.0.1:7632"}`, ok: false},
		{name: "not ready", in: `{"status":"starting","tcp_endpoint":"127.0.0.1:7632"}`, ok: false},
		{name: "invalid json", in: `not json`, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseServeResult([]byte(tt.in))
			if tt.ok && err != nil {
				t.Fatalf("parseServeResult() error = %v, want nil", err)
			}
			if !tt.ok && err == nil {
				t.Fatal("parseServeResult() error = nil, want error")
			}
		})
	}
}

// asRuntimeError 是 errors.As 的本地包装，避免测试文件重复导入 errors。
func asRuntimeError(err error, out **Error) bool {
	for err != nil {
		if e, ok := err.(*Error); ok {
			*out = e
			return true
		}
		unwrapped, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapped.Unwrap()
	}
	return false
}
