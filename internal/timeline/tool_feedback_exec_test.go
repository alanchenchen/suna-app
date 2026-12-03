package timeline

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestExecTimingProjection(t *testing.T) {
	for _, tc := range []struct {
		name, wire string
		wantStatus string
		want       *int64
	}{
		{"foreground success", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":1234}`, "exited", int64Ptr(1234)},
		{"failed timeout", `{"kind":"exec","action":"run","exec_status":"timed_out","duration_ms":0}`, "timed_out", int64Ptr(0)},
		{"job running", `{"kind":"exec","action":"status","exec_status":"running","duration_ms":42}`, "running", int64Ptr(42)},
		{"wrong kind", `{"kind":"other","action":"status","exec_status":"running","duration_ms":42}`, "", nil},
		{"bad action", `{"kind":"exec","action":"bad","exec_status":"running","duration_ms":42}`, "", nil},
		{"unknown status", `{"kind":"exec","action":"run","exec_status":"future","duration_ms":42}`, "", nil},
		{"missing status", `{"kind":"exec","action":"run","duration_ms":42}`, "", nil},
		{"negative", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":-1}`, "exited", nil},
		{"fraction", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":1.5}`, "exited", nil},
		{"string", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":"5"}`, "exited", nil},
		{"overflow duration", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":9223372036855}`, "exited", nil},
		{"imprecise", `{"kind":"exec","action":"run","exec_status":"exited","duration_ms":9007199254740992}`, "exited", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m map[string]any
			if err := json.Unmarshal([]byte(tc.wire), &m); err != nil {
				t.Fatal(err)
			}
			got := projectToolFeedback(protocol.ToolEndParams{Tool: "exec", Error: true, Metadata: m})
			if got.ExecStatus != tc.wantStatus || (got.ExecDurationMs == nil) != (tc.want == nil) || (tc.want != nil && *got.ExecDurationMs != *tc.want) {
				t.Fatalf("got status %q duration %v, want %q %v", got.ExecStatus, got.ExecDurationMs, tc.wantStatus, tc.want)
			}
		})
	}
	for _, n := range []float64{math.NaN(), math.Inf(1), math.Inf(-1)} {
		if observedCount(n) != nil {
			t.Fatalf("accepted %v", n)
		}
	}
}

func int64Ptr(n int64) *int64 { return &n }
