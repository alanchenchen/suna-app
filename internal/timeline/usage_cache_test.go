package timeline

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestUsageCacheReadPresenceAndValidation(t *testing.T) {
	tl := New()
	tl.Reset("chat")
	for _, tc := range []struct {
		wire  string
		known bool
		count int
	}{
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":12400}`, true, 12400},
		{`{"session_id":"chat","input_tokens":16000}`, false, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":0}`, true, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":null}`, false, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":-1}`, false, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":16001}`, false, 0},
	} {
		pushWire(t, tl, protocol.NotifyAgentUsage, tc.wire)
		u := tl.LatestUsage()
		if u.InputTokens != 16000 || u.CacheReadKnown != tc.known || u.CacheReadTokens != tc.count {
			t.Errorf("usage for %s = %+v", tc.wire, u)
		}
	}
}
