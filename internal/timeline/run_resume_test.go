package timeline

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
)

func TestResumeV0323SendsEmptyParamsAndDedupesUntilRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	calls := make(chan protocol.Request, 2)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		dec, enc := json.NewDecoder(conn), json.NewEncoder(conn)
		for {
			var req protocol.Request
			if dec.Decode(&req) != nil {
				return
			}
			result := json.RawMessage(`{}`)
			if req.Method == protocol.MethodRuntimeHello {
				methods := append(append([]string(nil), protocol.RequiredMethods...), protocol.MethodAgentResumeRun)
				result, _ = json.Marshal(protocol.HelloResult{Catalog: protocol.Catalog{Methods: methods}})
			} else {
				select {
				case calls <- req:
				case <-ctx.Done():
					return
				}
			}
			if enc.Encode(protocol.Response{JSONRPC: "2.0", ID: req.ID, Result: result}) != nil {
				return
			}
		}
	}()
	conn, _, err := runtime.Dial(ctx, listener.Addr().String(), "test", "0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"failed","resume_available":true}`)
	failed := tl.Run()
	c := NewController(conn, tl)
	if err := c.Resume(ctx, "wrong-session", failed); err == nil {
		t.Fatal("resume accepted stale session")
	}
	if err := c.Resume(ctx, "s1", failed); err != nil {
		t.Fatal(err)
	}
	select {
	case req := <-calls:
		params, err := json.Marshal(req.Params)
		if err != nil || req.Method != protocol.MethodAgentResumeRun || string(params) != "{}" {
			t.Fatalf("wire call = %s %s (%v)", req.Method, params, err)
		}
	default:
		t.Fatal("missing resume request")
	}
	if !c.ResumePending(failed) || c.Resume(ctx, "s1", failed) == nil {
		t.Fatal("successful response cleared wait or allowed duplicate")
	}
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r2","state":"running"}`)
	if c.ResumePending(failed) || c.Resume(ctx, "s1", failed) == nil {
		t.Fatal("resume not invalidated by new run")
	}
	select {
	case req := <-calls:
		t.Fatalf("unexpected extra RPC: %s", req.Method)
	default:
	}
}
