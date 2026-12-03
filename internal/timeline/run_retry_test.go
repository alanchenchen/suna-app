package timeline

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestRetryDelayUsesLiveReceiptOnly(t *testing.T) {
	tl := New()
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session:    protocol.SessionInfo{ID: "s1"},
		CurrentRun: &protocol.CurrentRunView{RunID: "r1", State: protocol.AgentRunRetrying},
	})
	if got := tl.Run(); !got.RetryReceivedAt.IsZero() || got.DelayMs != 0 {
		t.Fatalf("snapshot invented delay: %+v", got)
	}

	retry := `{"session_id":"s1","run_id":"r1","state":"retrying","attempt":2,"delay_ms":8321,"elapsed_ms":2250}`
	before := time.Now()
	pushWire(t, tl, "agent.run", retry)
	first := tl.Run()
	if first.RetryReceivedAt.Before(before) || first.RetryReceivedAt.After(time.Now()) || first.DelayMs != 8321 || first.Attempt != 2 {
		t.Fatalf("missing live delay: %+v", first)
	}
	pushWire(t, tl, "agent.run", retry)
	if got := tl.Run(); got.RetryReceivedAt != first.RetryReceivedAt {
		t.Fatal("duplicate retry reset countdown")
	}
	// 等到系统时钟走过一个 tick 再发下一次重试：Windows 的时钟粒度约
	// 15ms，同一 tick 内两次 time.Now 相等，无法区分「新的重试」与「重复通知」。
	waitClockAfter(t, first.RetryReceivedAt)
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"retrying","attempt":3,"delay_ms":16000,"elapsed_ms":10900}`)
	if got := tl.Run(); !got.RetryReceivedAt.After(first.RetryReceivedAt) || got.DelayMs != 16000 {
		t.Fatalf("new retry did not start its own countdown: %+v", got)
	}
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running"}`)
	if got := tl.Run(); !got.RetryReceivedAt.IsZero() || got.DelayMs != 0 {
		t.Fatalf("running retained retry delay: %+v", got)
	}
}

// waitClockAfter 等到系统时钟严格晚于 ts，最多等 250ms。
// 时钟始终不前进时跳过：这种环境下无法区分先后顺序，不是产品缺陷。
func waitClockAfter(t *testing.T, ts time.Time) {
	t.Helper()
	deadline := time.Now().Add(250 * time.Millisecond)
	for !time.Now().After(ts) {
		if time.Now().After(deadline) {
			t.Skip("system clock did not advance; cannot order retry countdowns")
		}
		time.Sleep(time.Millisecond)
	}
}
