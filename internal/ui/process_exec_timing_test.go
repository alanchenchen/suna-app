package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

func TestExecTimingUsesOnlyRuntimeSnapshot(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct{ name, start, end, want string }{
		{"foreground excludes approval", `{"id":"t","tool":"exec","params":{"command":"x"}}`, `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"run","exec_status":"exited","duration_ms":1234}}`, "1.2s"},
		{"failed command still has duration", `{"id":"t","tool":"exec","params":{}}`, `{"id":"t","tool":"exec","error":true,"metadata":{"kind":"exec","action":"run","exec_status":"timed_out","duration_ms":250}}`, "250ms"},
		{"background launch", `{"id":"t","tool":"exec","params":{"background":true}}`, `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"run","exec_status":"running","duration_ms":10}}`, ""},
		{"running job", `{"id":"t","tool":"exec","params":{"action":"status"}}`, `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"status","exec_status":"running","duration_ms":7100}}`, msg.ProcessExecJobElapsed("7.1s")},
		{"stop partial", `{"id":"t","tool":"exec","params":{"action":"stop"}}`, `{"id":"t","tool":"exec","error":true,"metadata":{"kind":"exec","action":"stop","exec_status":"running","duration_ms":12000}}`, msg.ProcessExecJobElapsed("12.0s")},
		{"stopped job", "", `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"stop","exec_status":"stopped","duration_ms":12000}}`, msg.ProcessExecJobTotal("12.0s")},
		{"old runtime", `{"id":"t","tool":"exec","params":{}}`, `{"id":"t","tool":"exec"}`, ""},
		{"missing duration", `{"id":"t","tool":"exec","params":{}}`, `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"run","exec_status":"exited"}}`, ""},
		{"bad status", `{"id":"t","tool":"exec","params":{}}`, `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"run","exec_status":"oops","duration_ms":20}}`, ""},
		{"cancelled launch unknown parameters", "", `{"id":"t","tool":"exec","metadata":{"kind":"exec","action":"run","exec_status":"cancelled","duration_ms":20}}`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tl := timeline.New()
			if tc.start != "" {
				tl.HandleNotification(protocol.Notification{Method: "agent.tool_start", Params: []byte(tc.start)})
			}
			tl.HandleNotification(protocol.Notification{Method: "agent.tool_end", Params: []byte(tc.end)})
			entry := *tl.Entries()[0]
			// Pretend the approval lasted an hour. It must never influence exec.
			entry.ToolStartedAt = time.Now().Add(-time.Hour)
			entry.ToolEndedAt = time.Now()
			if got := toolElapsed(nil, msg, &entry); got != tc.want {
				t.Fatalf("got %q want %q", got, tc.want)
			}
		})
	}
}

func TestExecGuardAndRunningNeverTick(t *testing.T) {
	ms := int64(5000)
	for _, status := range []timeline.ToolStatus{timeline.ToolGuard, timeline.ToolRunning, timeline.ToolRejected} {
		entry := &timeline.Entry{Tool: "exec", ToolStatus: status, ToolStartedAt: time.Now().Add(-time.Hour), ToolFeedback: timeline.ToolFeedback{Action: "run", ExecStatus: "exited", ExecDurationMs: &ms}}
		if got := toolElapsed(nil, locales.In("en"), entry); got != "" {
			t.Fatalf("%s showed %q", status, got)
		}
	}
}
