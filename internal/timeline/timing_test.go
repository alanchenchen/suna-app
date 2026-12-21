package timeline

import (
	"testing"
)

// 生成速度与 Runtime/TUI 同口径：Σ(output-1) / Σ(last-first)，无效计时不污染速度。
func TestTurnSpeedUsesDecodeWindow(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`)
	// 有效请求：output 101, first 1000, last 3000 → decode 2000, speed output 100。
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","run_id":"r1","input_tokens":100,"output_tokens":101,"duration_ms":4000,"first_token_ms":1000,"last_token_ms":3000}`)
	// 缺 last_token_ms：计入 token 展示，但不进速度。
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","run_id":"r1","input_tokens":50,"output_tokens":10,"duration_ms":500,"first_token_ms":100}`)
	// 首末相等：decode 区间无效。
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","run_id":"r1","input_tokens":50,"output_tokens":10,"duration_ms":500,"first_token_ms":500,"last_token_ms":500}`)
	u := tl.LatestUsage()
	speed, ok := u.TurnSpeed()
	if !ok || speed < 49.9 || speed > 50.1 {
		t.Fatalf("speed = %v ok=%v, want 50", speed, ok)
	}
	if u.TurnOutputTokens != 121 || u.TurnInputTokens != 200 {
		t.Fatalf("tokens = %d/%d, want 121/200", u.TurnOutputTokens, u.TurnInputTokens)
	}
	// 首 token 平均只除有测量值的请求数。
	if got := u.TurnFirstToken(); got.Milliseconds() != 533 {
		t.Fatalf("first token avg = %v, want 533ms", got)
	}
}

// 上下文主百分比用 estimated_context_tokens；缺失时才退回 context_tokens。
func TestUsageContextPrefersEstimated(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","input_tokens":1000,"output_tokens":10,"context_tokens":100000,"estimated_context_tokens":90000,"context_window":1000000}`)
	if got := tl.LatestUsage(); got.ContextTokens != 90000 || got.ContextPercent() != 9 {
		t.Fatalf("context = %d (%d%%), want 90000 (9%%)", got.ContextTokens, got.ContextPercent())
	}
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","input_tokens":1000,"output_tokens":10,"context_tokens":100000,"context_window":1000000}`)
	if got := tl.LatestUsage(); got.ContextTokens != 100000 {
		t.Fatalf("fallback context = %d, want 100000", got.ContextTokens)
	}
}

// duration_ms 存在即为权威值，0ms 也是有效值；终态时长写入本轮汇总。
func TestZeroDurationIsMeasured(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"done","duration_ms":0}`)
	entries := tl.Entries()
	if len(entries) != 1 || entries[0].Kind != KindTurnDuration || entries[0].TurnDuration != 0 {
		t.Fatalf("zero duration marker = %+v", entries)
	}
	if got := tl.LatestUsage().TurnElapsedMs; got == nil || *got != 0 {
		t.Fatalf("turn elapsed = %v, want 0", got)
	}
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","run_id":"r1","id":"t1","tool":"readfile","params":{}}`)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","run_id":"r1","id":"t1","tool":"readfile","result":"ok","duration_ms":0}`)
	if e := tl.Entries()[len(tl.Entries())-1]; !e.ToolDurationSet || e.ToolDurationMs != 0 {
		t.Fatalf("0ms tool duration treated as missing: %+v", e)
	}
	// 字段缺省（Guard 拒绝）不标记为已测量，避免回退本地计时。
	pushWire(t, tl, "agent.tool_start", `{"session_id":"s1","run_id":"r1","id":"t2","tool":"exec","params":{}}`)
	pushWire(t, tl, "agent.tool_end", `{"session_id":"s1","run_id":"r1","id":"t2","tool":"exec","result":"denied"}`)
	if e := tl.Entries()[len(tl.Entries())-1]; e.ToolDurationSet {
		t.Fatalf("absent tool duration marked set: %+v", e)
	}
}

// 网关攒到最后一次性推送时 decode 窗口只有几毫秒，不参与速度，
// 但输出 token 仍计入本轮展示。
func TestBurstyDecodeWindowSkippedForSpeed(t *testing.T) {
	tl := New()
	tl.Reset("s1")
	pushWire(t, tl, "agent.run", `{"session_id":"s1","run_id":"r1","state":"running","phase":"model"}`)
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","run_id":"r1","input_tokens":100,"output_tokens":591,"duration_ms":13957,"first_token_ms":13784,"last_token_ms":13785}`)
	if _, ok := tl.LatestUsage().TurnSpeed(); ok {
		t.Fatal("1ms decode window must not produce a speed")
	}
	if got := tl.LatestUsage().TurnOutputTokens; got != 591 {
		t.Fatalf("output tokens = %d, want 591", got)
	}
	pushWire(t, tl, "agent.usage", `{"session_id":"s1","run_id":"r1","input_tokens":100,"output_tokens":401,"duration_ms":6000,"first_token_ms":1000,"last_token_ms":3000}`)
	speed, ok := tl.LatestUsage().TurnSpeed()
	if !ok || speed < 199.9 || speed > 200.1 {
		t.Fatalf("speed = %v ok=%v, want 200 from the valid request only", speed, ok)
	}
}
