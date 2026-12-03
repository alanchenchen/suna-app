package app

import (
	"slices"
	"testing"

	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestFailedChatHandoffRetainsOldAttachment(t *testing.T) {
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	ctx := t.Context()
	if err := a.StartChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	old := a.CurrentSessionID()
	server.SetHistory(old, []map[string]any{{"role": "user", "content": "keep this message"}})
	if err := a.NewChat(ctx, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	target := a.CurrentSessionID()
	if err := a.SwitchChat(ctx, old); err != nil {
		t.Fatal(err)
	}
	before := len(server.Calls())
	server.FailNext(protocol.MethodSessionAttach, "cannot attach target")
	if err := a.SwitchChat(ctx, target); err == nil {
		t.Fatal("SwitchChat succeeded despite failed attach")
	}
	server.FailNext(protocol.MethodSessionCreate, "cannot create target")
	if err := a.NewChat(ctx, t.TempDir()); err == nil {
		t.Fatal("NewChat succeeded despite failed create")
	}
	if got := a.CurrentSessionID(); got != old {
		t.Fatalf("local attachment = %q, want %q", got, old)
	}
	if got := a.Timeline().Entries(); len(got) != 1 || got[0].Text != "keep this message" {
		t.Fatalf("old timeline was not preserved: %+v", got)
	}
	for _, info := range server.Sessions() {
		want := 0
		if info.ID == old {
			want = 1
		}
		if info.ClientCount != want {
			t.Fatalf("Runtime session %q has %d clients, want %d", info.ID, info.ClientCount, want)
		}
	}
	if err := a.SwitchChat(ctx, target); err != nil {
		t.Fatal(err)
	}
	for _, info := range server.Sessions() {
		want := 0
		if info.ID == target {
			want = 1
		}
		if info.ClientCount != want {
			t.Fatalf("Runtime session %q has %d clients after handoff, want %d", info.ID, info.ClientCount, want)
		}
	}
	want := []string{protocol.MethodSessionAttach, protocol.MethodSessionCreate, protocol.MethodSessionAttach}
	if got := server.Calls()[before:]; !slices.Equal(got, want) {
		t.Fatalf("handoff RPCs = %v, want %v", got, want)
	}
}
