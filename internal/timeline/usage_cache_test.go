package timeline

import (
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestUsageCacheReadPresenceAndValidation(t *testing.T) {
	tl := New()
	tl.Reset("chat")
	// 未上报当 0 计：Runtime 的 cache_read_tokens 带 omitempty，未命中时根本不发。
	for _, tc := range []struct {
		wire string
		want int
	}{
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":12400}`, 12400},
		{`{"session_id":"chat","input_tokens":16000}`, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":0}`, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":null}`, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":-1}`, 0},
		{`{"session_id":"chat","input_tokens":16000,"cache_read_tokens":16001}`, 0},
	} {
		tl.Reset("chat")
		pushWire(t, tl, protocol.NotifyAgentUsage, tc.wire)
		u := tl.LatestUsage()
		if u.TurnInputTokens != 16000 || u.TurnCacheRead != tc.want {
			t.Errorf("usage for %s = %+v", tc.wire, u)
		}
	}
}
