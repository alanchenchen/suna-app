package app

import (
	"bufio"
	"context"
	"errors"
	"net"
	"slices"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
)

func connectFake(t *testing.T, server *fakeruntime.Server) *App {
	t.Helper()
	a := New()
	a.SetEndpointForTest(server.Endpoint())
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel() // 只结束 Connect 请求，不能结束 watcher。
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestReconnectRestoresSelectionAndClosesFailedAttempt(t *testing.T) {
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	if err := a.NewChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	selected := a.CurrentSessionID()
	if err := a.NewChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	other := a.CurrentSessionID()
	if err := a.SwitchChat(ctx, selected); err != nil {
		t.Fatal(err)
	}
	server.SetSessionStatus(selected, string(protocol.SessionStatusRunning))
	server.SetHistory(selected, []map[string]any{{"role": "assistant", "content": "restored from Runtime"}})
	// 修改只发生在 Runtime，旧连接没有收到推送。
	server.SetConfig(protocol.ConfigParams{Models: nil, Locale: "en"})
	server.FailNext(protocol.MethodSessionAttach, "temporary restore failure")

	// 失败的恢复尝试不能发布 ready 或替换原 Store / Timeline。
	oldStore, oldTimeline := a.Sessions(), a.Timeline()
	ready := make(chan struct{}, 1)
	a.SetOnChange(func() {
		if a.Status() == StatusReady && a.Sessions() != oldStore {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	})
	before := len(server.Calls())
	server.DisconnectClients()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatalf("reconnect did not become ready: status=%v, calls=%v", a.Status(), server.Calls()[before:])
	}
	if got := a.CurrentSessionID(); got != selected {
		t.Fatalf("selection = %q, want running session %q, not %q", got, selected, other)
	}
	if got := a.Timeline().Entries(); a.Timeline() == oldTimeline || len(got) != 1 || got[0].Text != "restored from Runtime" {
		t.Fatalf("timeline did not recover authoritative snapshot: %+v", got)
	}
	if got := a.Config(); got == nil || len(got.Models) != 0 || got.ActiveModel != "" || got.Locale != "en" {
		t.Fatalf("reconnect Config() = %+v, want fresh empty Runtime configuration", got)
	}
	want := []string{protocol.MethodRuntimeHello, protocol.MethodConfigGet, protocol.MethodSessionList, protocol.MethodSessionAttach,
		protocol.MethodRuntimeHello, protocol.MethodConfigGet, protocol.MethodSessionList, protocol.MethodSessionAttach}
	if got := server.Calls()[before:]; !slices.Equal(got, want) {
		t.Fatalf("reconnect RPCs = %v, want %v", got, want)
	}
	if err := server.WaitForConnCount(ctx, 1); err != nil {
		t.Fatal(err)
	}
	if got := a.Sessions().Current().Status; got != protocol.SessionStatusRunning {
		t.Fatalf("restored status = %v, want running", got)
	}
	// UI 的手动重试路径总会再调用 Restore；不能覆盖已恢复的用户选择。
	if err := a.Restore(ctx); err != nil || a.CurrentSessionID() != selected {
		t.Fatalf("Restore after reconnect: id=%q err=%v", a.CurrentSessionID(), err)
	}
	a.Shutdown(ctx)
	if err := server.WaitForConnCount(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if got := server.Calls()[before:]; !slices.Equal(got, append(want, protocol.MethodSessionDetach)) {
		t.Fatalf("reconnect/shutdown RPCs = %v", got)
	}
}

func TestReconnectPreservesEmptySelection(t *testing.T) {
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.NewChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := a.NewChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := a.ClearChat(ctx); err != nil {
		t.Fatal(err)
	}
	oldStore, oldConfig := a.Sessions(), a.Config()
	if oldConfig == nil || len(oldConfig.Models) == 0 {
		t.Fatal("expected configured Runtime before reconnect")
	}
	server.OmitConfigGet()
	ready := make(chan struct{}, 1)
	a.SetOnChange(func() {
		if a.Status() == StatusReady && a.Sessions() != oldStore {
			select {
			case ready <- struct{}{}:
			default:
			}
		}
	})
	before := len(server.Calls())
	server.DisconnectClients()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("reconnect did not become ready")
	}
	if a.CurrentSessionID() != "" || a.Sessions().Count() != 1 {
		t.Fatalf("after reconnect: selected=%q, sessions=%d, want empty selection and one catalog entry", a.CurrentSessionID(), a.Sessions().Count())
	}
	if got := a.Config(); got != nil {
		t.Fatalf("reconnect retained old config without config.get capability: %+v", got)
	}
	want := []string{protocol.MethodRuntimeHello, protocol.MethodSessionList}
	if got := server.Calls()[before:]; !slices.Equal(got, want) {
		t.Fatalf("reconnect RPCs = %v, want %v", got, want)
	}
}

func stalledHello(t *testing.T) (string, <-chan struct{}) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	hello := make(chan struct{})
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		reader := bufio.NewReader(conn)
		if _, err := reader.ReadBytes('\n'); err == nil {
			close(hello)
			_, _ = reader.ReadByte() // 等待客户端关闭连接，不发送 hello response。
		}
	}()
	return listener.Addr().String(), hello
}

func TestCloseDuringHelloPreventsPublishing(t *testing.T) {
	server := fakeruntime.New(t)
	// 一个普通 TCP listener 持有 hello 不回复，由测试控制取消时机。
	listener, helloRead := stalledHello(t)
	a := New()
	a.SetEndpointForTest(listener)
	done := make(chan error, 1)
	go func() { done <- a.Connect(t.Context()) }()
	select {
	case <-helloRead:
	case <-time.After(5 * time.Second):
		t.Fatal("did not observe runtime.hello")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-done:
		if err == nil {
			t.Fatal("Connect returned success after Close")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("in-flight Connect did not stop after Close")
	}
	if a.Status() == StatusReady || a.Control() != nil || a.Hello() != nil {
		t.Fatal("connection published after Close")
	}
	a.SetEndpointForTest(server.Endpoint())
	if err := a.Connect(t.Context()); !errors.Is(err, errAppClosed) {
		t.Fatalf("Connect after Close = %v, want closed", err)
	}
	if server.ConnCount() != 0 {
		t.Fatal("closed App opened a new connection")
	}
}
