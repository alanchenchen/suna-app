// Package timeline 维护当前会话的时间线状态。
//
// 它把 Runtime 的 agent.* 与 session.user_message notification 收敛成一份可渲染
// 的有序条目列表，并负责：
//   - assistant / reasoning delta 的批量合并（禁止 token 级重绘）；
//   - 工具行 start → guard → end 的状态推进；
//   - Guard / AskUser 交互的挂起与关闭；
//   - run 生命周期、retry、失败与恢复能力。
//
// 边界：本包不解析自由文本判断状态，所有状态都来自结构化字段。
package timeline

import (
	"sync"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// Kind 是时间线条目的种类。
type Kind string

const (
	KindUser         Kind = "user"
	KindAssistant    Kind = "assistant"
	KindReasoning    Kind = "reasoning"
	KindTool         Kind = "tool"
	KindSkillLoad    Kind = "skill_load"
	KindNotice       Kind = "notice"
	KindTurnDuration Kind = "turn_duration"
	KindCompact      Kind = "compact"
)

// ToolStatus 是工具行状态。
type ToolStatus string

const (
	ToolRunning   ToolStatus = "running"
	ToolGuard     ToolStatus = "guard"
	ToolDone      ToolStatus = "done"
	ToolFailed    ToolStatus = "failed"
	ToolRejected  ToolStatus = "rejected"
	ToolUnknown   ToolStatus = "unknown"
	ToolCancelled ToolStatus = "cancelled"
)

// Entry 是时间线上的一条可渲染条目。
//
// 已发布的 Entry 是只读版本（包括 UserParts、ToolParams 和 ToolFeedback）。变化时替换版本而不改变 ID，
// UI 应按 ID 复用行；旧版本可安全留在上一帧中。
type Entry struct {
	ID   string
	Kind Kind

	// Text 是用户/助手正文；Reasoning 时为思考原文。实时用户消息以 UserParts 为准。
	Text string
	// UserParts 保留已接受的实时用户消息原始顺序，不把图片降为文本。
	UserParts []protocol.MessagePart
	// SnapshotParts 是快照里的结构化块；实时消息用 UserParts。
	// 两者同形，UI 按同一个渲染路径处理。
	SnapshotParts []protocol.MessagePart
	// Streaming 表示该条仍在流式接收，UI 据此显示光标。
	Streaming bool
	// StartedAt 是条目开始时间：思考/回复的首个 delta 到达时记录，
	// 用于展示思考耗时与回复耗时。
	StartedAt time.Time
	// EndedAt 是本地观察到的流式结束时间；零值表示未知或仍在进行中。
	EndedAt time.Time

	// Compact 是实时观察到的 applied 成果；快照不会生成此行。
	Compact *protocol.CompactState

	// TurnDuration 仅用于 KindTurnDuration，是同一 run 实时首个 running 到终态的耗时。
	// Runtime 在终态给出权威 duration_ms 时优先用它，本地计时只在缺失时生效。
	TurnDuration time.Duration

	// Tool 相关字段。
	Tool       string
	ToolParams map[string]any
	ToolStatus ToolStatus
	// Intent 是 Runtime 在 tool_start 公布的面向用户的一步意图，模型用用户语言书写。
	// 可能为空：模型未提供时不补造，UI 退回操作名。
	Intent string
	// GuardReason 是 Runtime 拒绝该工具时给出的原因原文（自由文本，可能含路径）。
	// 只在 ToolRejected 时可信；空值表示 Runtime 未提供，不猜。
	GuardReason string
	// AskAnswer 是用户对 askuser 的回答原文。
	// 只有 askuser 工具会填：它本来就是用户自己输入的，不引入额外泄露。
	// 仅实时可见：快照不带工具结果正文，重连后这一项为空。
	AskAnswer string
	// ToolFeedback 是实时结果元数据的安全投影；快照没有这些字段。
	ToolFeedback  ToolFeedback
	ToolStartedAt time.Time
	ToolEndedAt   time.Time
	// ToolDurationMs 是 Runtime 上报的执行段耗时（不含审批等待）；
	// ToolDurationSet 区分 0ms 与未上报，缺省时 UI 才用本地观察时间。
	ToolDurationMs  int64
	ToolDurationSet bool

	// SkillName 来自 skill.load；通知与 skill_load 工具唯一匹配时更新原工具行。
	SkillName   string
	SkillLoaded bool

	// SubtaskParent 非空表示该工具行属于某个 spawn 子任务。
	// 由 tool_call_id 的 "spawn:<parent>:<child>" 约定解析而来。
	SubtaskParent string

	index int // 用于 O(1) 替换条目版本，不移动它在时间线上的位置。
}

// Interaction 是挂起中的 Guard / AskUser 交互。
type Interaction struct {
	ID          string
	Kind        protocol.RunWaitingType
	CanReply    bool
	Question    string
	Options     []string
	AllowCustom bool

	Tool          string
	ToolCallID    string
	ToolParams    map[string]any
	ReadOnly      bool
	Reason        string
	ReviewCode    string
	ReviewMessage string

	toolEnded bool // 等待期间观察到 tool_end；resolve 与工具结果可能乱序。
}

// Run 是当前 run 的可渲染状态。
type Run struct {
	ID              string
	State           protocol.AgentRunState
	Phase           protocol.AgentRunPhase // Runtime 最近明确报告的 phase，不由 UI 阶段反推。
	Stage           Stage                  // 当前可展示动作；不表示协议状态或权限。
	StageStartedAt  time.Time              // 本地观察到的起点；快照不提供起点。
	CanControl      bool
	ResumeAvailable bool
	Error           *protocol.ModelError
	RunError        *protocol.RunError

	Attempt         int
	DelayMs         int64
	ElapsedMs       int64
	BudgetMs        int64
	RetryReceivedAt time.Time // 仅在实时收到重试延迟时记录；attach 快照不补造起点。
	// Retried 是本轮是否进过重试。不能从 Attempt 推断：Runtime 只在 retrying
	// 事件带 attempt，恢复后的 running 会把它覆盖回 0。
	Retried bool

	StartedAt time.Time // 首次观察到带 run ID 的 live running 的时间；从快照恢复时未知。
}

// Active 报告 run 是否处于进行中（含重试与取消中）。
func (r *Run) Active() bool {
	if r == nil {
		return false
	}
	switch r.State {
	case protocol.AgentRunRunning, protocol.AgentRunRetrying, protocol.AgentRunCancelling:
		return true
	}
	return false
}

// Usage 是最近一次用量统计。
//
// 只保留界面与聚合真正要用的字段：单次请求的 token 明细不单独存，
// 本轮累计已经覆盖了所有展示需求。
type Usage struct {
	ContextTokens int
	ContextWindow int

	// 本轮累计：跨同一 run 的多次模型请求。
	//
	// 只累加能真实相加的量：输出是每轮新生成的，缓存读与输入是同一份
	// 上下文的重复读取，所以缓存命中率按总输入加权，而不是各次平均。
	TurnRunID        string
	TurnInputTokens  int
	TurnOutputTokens int
	TurnCacheRead    int
	TurnDurationMs   int64
	// TurnFirstTokenMs 只累加有首 token 测量值的请求，配上 TurnFirstTokenSamples
	// 才能算单次平均；单独展示合计没有意义，缺失请求不能当 0 拉低均值。
	TurnFirstTokenMs      int64
	TurnFirstTokenSamples int
	TurnRequests          int
	// TurnDecodeMs / TurnSpeedOutput 只累计首末 token 都有效且可测量的请求：
	// decode = last_token_ms - first_token_ms，output = output_tokens - 1。
	TurnDecodeMs    int64
	TurnSpeedOutput int64
	// TurnElapsedMs 是终态 agent.run 的本轮墙钟时间；nil 表示未知。
	TurnElapsedMs *int64
	// TurnRetried 表示本轮有过重试（新协议 duration_ms 已不含重试等待）。
	TurnRetried bool
}

// TurnFirstToken 是本轮有测量值的请求的单次首 token 平均耗时。
//
// 首 token 是每次请求各自的指标，直接相加只会随着请求数变大，
// 所以这里只除有数据的请求数，给读者一个能横向比较的值。
func (u Usage) TurnFirstToken() time.Duration {
	if u.TurnFirstTokenMs <= 0 || u.TurnFirstTokenSamples <= 0 {
		return 0
	}
	return time.Duration(u.TurnFirstTokenMs/int64(u.TurnFirstTokenSamples)) * time.Millisecond
}

// minSpeedDecodeMs 是生成速度的可信下限。
//
// 网关把输出攒到最后一次性推送（如非流式 tool call）时 last-first 只有
// 几毫秒，按公式会算出几万 token/s；窗口太短的结果不参与本轮速度。
// 只按窗口过滤，不设速度上限：高速模型本来就可能超过 1000 tps，
// 250ms 保留 300+ tps 的正常短窗口（实测 DeepSeek 300–450 tps 的窗口都 ≥250ms），
// 只丢掉明显是攒批的瞬间窗口。
const minSpeedDecodeMs int64 = 250

// TurnSpeed 是本轮的生成速度：Σ(output_tokens-1) / Σ(last_token_ms-first_token_ms)。
//
// 只统计首末 token 都有效、decode 窗口至少 minSpeedDecodeMs 的请求；
// 不可测时返回 false，由 UI 显示占位符，不猜速度。
func (u Usage) TurnSpeed() (float64, bool) {
	if u.TurnSpeedOutput <= 0 || u.TurnDecodeMs <= 0 {
		return 0, false
	}
	return float64(u.TurnSpeedOutput) / (float64(u.TurnDecodeMs) / 1000), true
}

// TurnCachePercent 是本轮的缓存命中率：总缓存读 / 总输入。
//
// 第二个返回值表示数据是否可信；无输入或缓存值越界时不可信。
func (u Usage) TurnCachePercent() (float64, bool) {
	if u.TurnInputTokens <= 0 || u.TurnCacheRead < 0 || u.TurnCacheRead > u.TurnInputTokens {
		return 0, false
	}
	return 100 * float64(u.TurnCacheRead) / float64(u.TurnInputTokens), true
}

// ContextPercent 返回上下文占用百分比；窗口未知时返回 0。
func (u Usage) ContextPercent() int {
	if u.ContextWindow <= 0 || u.ContextTokens <= 0 {
		return 0
	}
	return u.ContextTokens * 100 / u.ContextWindow
}

// Timeline 是当前会话的时间线状态。
//
// 并发：所有导出方法可在任意 goroutine 调用；内部一把锁保护全部字段。
// 回调在锁外执行，避免 UI 更新阻塞协议分发。
type Timeline struct {
	mu sync.RWMutex

	sessionID string
	entries   []*Entry
	// 仅条目变更才增加版本；用量和运行提示刷新不需要重新投影历史。
	entriesRevision uint64
	// 非末尾正文的变更记录在这里，便于流式更新只替换最后一行。
	historyRevision uint64
	byID            map[string]*Entry
	stream          *textStream
	// 当前批次中未见到结果的调用；快照只补齐该批 ID，不登记历史或起点。
	activeTools map[string]struct{}
	// 无法关联到工具调用时，仅按名称追踪没有完成通知的独立加载行。
	pendingSkills map[string]string

	run         *Run
	interaction *Interaction
	// steering 是运行中排队的消息，不混入 entries。
	steering []*Steering
	// returnedSteering 是 removed / rejected 后尚未退回草稿的正文，按提交顺序。
	returnedSteering []string
	usage            Usage

	// compact 只跟踪当前会话的压缩提示，不是时间线替换或事件重放的边界。
	compact *protocol.CompactState
	// compactAppliedAt 是收到 applied 的本地时刻，用于短暂提示。
	compactAppliedAt time.Time
	// compactReceivedAt 是首次收到当前 compact_id 的本地时刻。
	// Runtime 只在状态变化时上报 elapsed，界面要每秒推进就得自己计时。
	compactReceivedAt time.Time
	// compactSeen 记录已观察到的压缩候选；true 表示终态。
	compactSeen map[string]bool
	// manualCompactID 是用户发起的手动压缩 ID；只有它需要展示未采用/失败结果。
	manualCompactID string

	// onChange 在状态变化时触发；delta 合并后由 Flush 统一通知。
	onChange func()
	// dirty 表示自上次通知以来有变化。
	dirty bool
}

func New() *Timeline {
	return &Timeline{byID: make(map[string]*Entry)}
}

// SetOnChange 注册变化回调。
func (t *Timeline) SetOnChange(fn func()) {
	t.mu.Lock()
	t.onChange = fn
	t.mu.Unlock()
}

// Reset 清空时间线，用于切换会话。
func (t *Timeline) Reset(sessionID string) {
	t.mu.Lock()
	t.sessionID = sessionID
	t.entries = nil
	t.markEntriesChanged(false)
	t.byID = make(map[string]*Entry)
	t.stream = nil
	t.activeTools = nil
	t.pendingSkills = nil
	t.run = nil
	t.interaction = nil
	t.clearSteering()
	t.returnedSteering = nil
	t.usage = Usage{}
	t.setCompact(nil, time.Time{})
	t.compactSeen = nil
	t.manualCompactID = ""
	t.dirty = true
	t.mu.Unlock()
	t.Flush()
}

// Flush 在锁外通知一次变化。
//
// delta 合并策略：调用方按批处理追加文本后统一 Flush，避免每个 token
// 触发一次全量 view 重建。
func (t *Timeline) Flush() {
	t.mu.Lock()
	if !t.dirty {
		t.mu.Unlock()
		return
	}
	t.dirty = false
	fn := t.onChange
	t.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (t *Timeline) markDirty() { t.dirty = true }

func (t *Timeline) Entries() []*Entry {
	t.mu.RLock()
	out := make([]*Entry, len(t.entries))
	copy(out, t.entries)
	t.mu.RUnlock()
	return out
}

// HasEntries 不复制历史，供空态判断。
func (t *Timeline) HasEntries() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.entries) > 0
}

// RefreshEntries 更新调用方独占的快照缓冲。changedFrom 为 -1（无变化）、
// 末尾正文索引（只需更新该行）或 0（重新投影）。不能在别的 Timeline 上复用版本。
func (t *Timeline) RefreshEntries(dst []*Entry, revision uint64) (entries []*Entry, nextRevision uint64, changedFrom int) {
	t.mu.RLock()
	defer t.mu.RUnlock()
	if revision == t.entriesRevision {
		return dst, revision, -1
	}
	n := len(t.entries)
	if n == 0 {
		return nil, t.entriesRevision, 0
	}
	if len(dst) == n && revision >= t.historyRevision {
		dst[n-1] = t.entries[n-1]
		return dst, t.entriesRevision, n - 1
	}
	if cap(dst) < n {
		dst = make([]*Entry, n, n+n/4)
	} else if len(dst) > n {
		clear(dst[n:])
	}
	dst = dst[:n]
	copy(dst, t.entries)
	return dst, t.entriesRevision, 0
}

// markEntriesChanged 在写锁内调用。只有不影响分组的末尾正文更新可以走快速路径。
func (t *Timeline) markEntriesChanged(tailOnly bool) {
	t.entriesRevision++
	if !tailOnly {
		t.historyRevision = t.entriesRevision
	}
	t.markDirty()
}

// Run 返回当前 run 的只读版本；无 run 时返回 nil。
func (t *Timeline) Run() *Run {
	t.mu.RLock()
	run := t.run
	t.mu.RUnlock()
	return run
}

// OwnWorkPending 在同一份锁内读取任务和决策状态，供重启前判断。
func (t *Timeline) OwnWorkPending() bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.run.Active() && t.run.CanControl || t.interaction != nil && t.interaction.CanReply
}

// Interaction 返回挂起中的交互；无交互时返回 nil。
func (t *Timeline) Interaction() *Interaction {
	t.mu.RLock()
	interaction := t.interaction
	t.mu.RUnlock()
	return interaction
}

func (t *Timeline) LatestUsage() Usage {
	t.mu.RLock()
	usage := t.usage
	t.mu.RUnlock()
	return usage
}

func (t *Timeline) Compact() *protocol.CompactState {
	t.mu.RLock()
	compact := t.compact
	t.mu.RUnlock()
	return compact
}

// append 追加一条条目并返回它；调用方必须已持有写锁。
func (t *Timeline) append(entry *Entry) *Entry {
	if entry.ID == "" {
		entry.ID = generateID()
	}
	if existing := t.byID[entry.ID]; existing != nil {
		return existing
	}
	entry.index = len(t.entries)
	t.entries = append(t.entries, entry)
	t.byID[entry.ID] = entry
	t.markEntriesChanged(false)
	return entry
}

// insertUser 在发送时的位置插入用户行；调用方持有写锁且已去重。
func (t *Timeline) insertUser(index int, entry *Entry) {
	if t.append(entry) != entry || index >= entry.index {
		return
	}
	copy(t.entries[index+1:], t.entries[index:entry.index])
	t.entries[index] = entry
	entry.index = index
	for i := index + 1; i < len(t.entries); i++ {
		// 移动内部索引也发布新版本，不能修改 UI 仍可能持有的条目。
		next := *t.entries[i]
		next.index = i
		t.entries[i], t.byID[next.ID] = &next, &next
	}
}

// updateEntry 发布一个不可变的新版本；调用方必须已持有写锁。
func (t *Timeline) updateEntry(entry *Entry, update func(*Entry)) {
	next := *entry
	update(&next)
	t.entries[next.index] = &next
	t.byID[next.ID] = &next
	t.markEntriesChanged(next.index == len(t.entries)-1 && (next.Kind == KindAssistant || next.Kind == KindReasoning))
}

// matchesSession 在持锁时过滤切换前已发出的通知；session_id 是可选字段。
func (t *Timeline) matchesSession(id string) bool {
	return id == "" || t.sessionID == "" || id == t.sessionID
}

// staleRun 报告事件带着上一条 run 的 ID。
//
// 新 run 开始后，旧 run 迟到的工具事件不能再往当前 run 里写行或改阶段；
// 不带 run_id 时无从判断，按 session 匹配接受。
func (t *Timeline) staleRun(runID string) bool {
	return runID != "" && t.run != nil && t.run.ID != "" && runID != t.run.ID
}

func (t *Timeline) entry(id string) *Entry {
	if id == "" {
		return nil
	}
	return t.byID[id]
}

// CompactAppliedAt 返回当前 applied 状态的本地时刻；其他状态返回零值。
func (t *Timeline) CompactAppliedAt() time.Time {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.compactAppliedAt
}

func (t *Timeline) CompactReceivedAt() time.Time {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.compactReceivedAt
}
