package timeline

import (
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// textStream 是当前可追加的最后一行；跨展示边界绝不重新打开已结束的行。
// Builder 的 String 只暴露已写入的前缀，已发布的帧可继续安全读取。
type textStream struct {
	id, runID string
	kind      Kind
	text      strings.Builder
}

// handleDelta 合并连续 delta；由调用方在批量窗口结束时统一 Flush。
func (t *Timeline) handleDelta(data []byte) {
	var p protocol.AgentDeltaParams
	if decode(data, &p) != nil || p.Content == "" {
		return
	}
	var kind Kind
	var stage Stage
	switch p.Kind {
	case protocol.AgentDeltaAssistant:
		kind, stage = KindAssistant, StageReplying
	case protocol.AgentDeltaReasoning:
		kind, stage = KindReasoning, StageReasoning
	default:
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.matchesSession(p.SessionID) {
		return
	}
	// v0.32.3 不发送 delta.run_id。关联当前已知 run，但不要创建假的 run 或授权。
	runID := p.RunID
	if t.run != nil {
		if !t.run.Active() || (runID != "" && t.run.ID != "" && runID != t.run.ID) {
			return
		}
		if runID == "" {
			runID = t.run.ID
		}
	}
	now := time.Now()
	if t.stream != nil && t.stream.runID == runID && t.stream.kind == kind {
		s := t.stream
		s.text.WriteString(p.Content)
		t.updateEntry(t.entry(s.id), func(e *Entry) { e.Text = s.text.String() })
	} else {
		t.finishStreaming(now)
		t.startStream(runID, kind, p.Content, now)
	}
	if t.run != nil && t.run.State == protocol.AgentRunRunning {
		t.setStage(stage, now)
	}
}

func (t *Timeline) startStream(runID string, kind Kind, text string, start time.Time) {
	s := &textStream{runID: runID, kind: kind}
	s.text.WriteString(text)
	e := t.append(&Entry{Kind: kind, Text: s.text.String(), Streaming: true, StartedAt: start})
	s.id = e.ID
	t.stream = s
}

// finishStreaming 只关闭当前行，保留文本和首次结束时间；调用方持有写锁。
func (t *Timeline) finishStreaming(now time.Time) {
	if s := t.stream; s != nil {
		t.updateEntry(t.entry(s.id), func(e *Entry) {
			e.Streaming = false
			if !e.StartedAt.IsZero() {
				e.EndedAt = now
			}
		})
		t.stream = nil
	}
}
