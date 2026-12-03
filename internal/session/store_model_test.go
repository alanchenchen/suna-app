package session

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestSessionUpdatedRefreshesOnlyCurrentMetadata(t *testing.T) {
	s := newStore()
	s.setCurrent(protocol.SessionInfo{ID: "session-1", ModelRef: "example-provider/initial"})
	before := s.Current()
	updated := protocol.SessionInfo{
		ID: "session-1", ModelRef: "example-provider/updated", Status: protocol.SessionStatusRunning,
	}
	params, err := json.Marshal(map[string]protocol.SessionInfo{"session": updated})
	if err != nil {
		t.Fatal(err)
	}
	if !s.HandleNotification(protocol.Notification{Method: protocol.NotifySessionUpdated, Params: params}) {
		t.Fatal("Store did not consume session.updated")
	}
	current := s.Current()
	if current == nil || *current != updated {
		t.Fatalf("session.updated did not replace the metadata: %+v", current)
	}
	if before.ModelRef != "example-provider/initial" {
		t.Fatal("Store mutated a previously published snapshot")
	}
	if info, ok := s.Lookup(updated.ID); !ok || info != *current {
		t.Fatalf("catalog metadata diverged from current snapshot: %+v", info)
	}
}
