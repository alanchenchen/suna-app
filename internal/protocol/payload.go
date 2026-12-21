// Package protocol：公开 method 的 params/result 与 notification 的 payload。
//
// 所有类型只镜像 docs/protocol.md 已文档化的字段。UI 只消费结构化字段判断
// 状态，不解析自由文本；未知字段忽略，未知枚举值按"未知"处理而非猜测。
package protocol

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------

// SessionStatus 是会话运行状态。
type SessionStatus string

const (
	SessionStatusIdle       SessionStatus = "idle"
	SessionStatusRunning    SessionStatus = "running"
	SessionStatusWaiting    SessionStatus = "waiting"
	SessionStatusCompacting SessionStatus = "compacting"
)

// SessionInfo 是 session catalog 的轻量条目。
type SessionInfo struct {
	ID             string        `json:"id"`
	Title          string        `json:"title,omitempty"`
	CWD            string        `json:"cwd"`
	ModelRef       string        `json:"model_ref,omitempty"`
	MessageCount   int           `json:"message_count"`
	CreatedAt      string        `json:"created_at"`
	UpdatedAt      string        `json:"updated_at"`
	LastAttachedAt string        `json:"last_attached_at,omitempty"`
	Status         SessionStatus `json:"status"`
	ClientCount    int           `json:"client_count"`
}

// SessionListParams 是 session.list 的入参。
type SessionListParams struct {
	CWD        string `json:"cwd,omitempty"`
	ActiveOnly bool   `json:"active_only,omitempty"`
}

// SessionListResult 是 session.list 的返回。
type SessionListResult struct {
	Sessions []SessionInfo `json:"sessions"`
}

// SessionCreateParams 是 session.create 的入参；CWD 必填。
type SessionCreateParams struct {
	CWD   string `json:"cwd"`
	Title string `json:"title,omitempty"`
}

// SessionAttachParams 是 session.attach 的入参。
// RequireActive 只用于 Join Active 的陈旧 UI 防护；Resume 必须为 false。
type SessionAttachParams struct {
	SessionID     string `json:"session_id"`
	RequireActive bool   `json:"require_active"`
}

// SessionUpdateParams 是 session.update 的入参。
// 只支持 title 与 model_ref：cwd 在 create 时确定，协议无修改路径。
type SessionUpdateParams struct {
	SessionID string  `json:"session_id"`
	Title     *string `json:"title,omitempty"`
	ModelRef  *string `json:"model_ref,omitempty"`
}

// SessionDeleteParams 是 session.delete 的入参。
type SessionDeleteParams struct {
	SessionID string `json:"session_id"`
}

// SessionDeleteResult 是 session.delete 的返回。
type SessionDeleteResult struct {
	Deleted bool `json:"deleted"`
}

// SessionDeletedParams 是 session.deleted 通知的载荷。
// 只携带 ID：客户端本地已有缓存，按 ID 移除即可。
type SessionDeletedParams struct {
	SessionID string `json:"session_id"`
}

// SessionDetachParams 是 session.detach 的入参。
type SessionDetachParams struct {
	SessionID string `json:"session_id"`
}

// ---------------------------------------------------------------------------
// Snapshot
// ---------------------------------------------------------------------------

// SnapshotMessage 是当前有效历史的展示投影，不是完整事件录像。
type SnapshotMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	// Parts 给出结构化文本与图片块，无需解析 Content 字符串。
	// 只有含图片的消息携带；无 Parts 时渲染 Content 文本。
	Parts         []MessagePart       `json:"parts,omitempty"`
	ToolCalls     []SnapshotToolCall  `json:"tool_calls,omitempty"`
	ToolCallID    string              `json:"tool_call_id,omitempty"`
	ToolStatus    string              `json:"tool_status,omitempty"`
	ObservedTools []SnapshotToolLabel `json:"observed_tools,omitempty"`
	Truncated     bool                `json:"truncated,omitempty"`
}

// SnapshotToolCall 是未压缩历史中的工具调用声明。
type SnapshotToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Intent    string `json:"intent,omitempty"`
}

// SnapshotToolLabel 仅描述已压缩历史的工具事实，不含观察全文。
type SnapshotToolLabel struct {
	Name   string `json:"name"`
	Intent string `json:"intent,omitempty"`
	Status string `json:"status,omitempty"`
}

// SessionSnapshot 是 session.attach / session.create 的返回。
type SessionSnapshot struct {
	Session    SessionInfo       `json:"session"`
	Messages   []SnapshotMessage `json:"messages,omitempty"`
	Compacted  bool              `json:"compacted,omitempty"`
	Compact    *CompactState     `json:"compact,omitempty"`
	CurrentRun *CurrentRunView   `json:"current_run,omitempty"`
}

// RunWaitingType 表示 run 正在等待的交互类型。
type RunWaitingType string

const (
	RunWaitingAsk   RunWaitingType = "ask"
	RunWaitingGuard RunWaitingType = "guard"
)

// CurrentRunView 是 Join running session 时的轻量当前 run 视图。
type CurrentRunView struct {
	RunID           string         `json:"run_id,omitempty"`
	State           AgentRunState  `json:"state,omitempty"`
	Status          SessionStatus  `json:"status"`
	Phase           AgentRunPhase  `json:"phase,omitempty"`
	AssistantBuffer string         `json:"assistant_buffer,omitempty"`
	ReasoningBuffer string         `json:"reasoning_buffer,omitempty"`
	WaitingType     RunWaitingType `json:"waiting_type,omitempty"`
	CanControl      bool           `json:"can_control"`
	// ElapsedMs 是 attach 时刻已运行的时长；用它恢复本地计时起点。
	ElapsedMs       int64             `json:"elapsed_ms,omitempty"`
	PendingSteering []SteeringMessage `json:"pending_steering,omitempty"`
	// PendingAsks / PendingGuards 是 attach 时仍未回复的交互，按当前连接计算 can_reply。
	PendingAsks   []AskUserParams      `json:"pending_asks,omitempty"`
	PendingGuards []GuardConfirmParams `json:"pending_guards,omitempty"`
}

// ---------------------------------------------------------------------------
// Message parts
// ---------------------------------------------------------------------------

// MessagePart 是用户输入的载体；纯文本也必须作为 text part 传入。
type MessagePart struct {
	Type   string        `json:"type"`
	Text   string        `json:"text,omitempty"`
	Source AttachmentRef `json:"source,omitempty"`
}

// AttachmentRef 描述媒体来源；对外协议只接受 path/url/attachment。
type AttachmentRef struct {
	Kind     string `json:"kind"`
	Path     string `json:"path,omitempty"`
	URL      string `json:"url,omitempty"`
	MimeType string `json:"mime_type,omitempty"`
	Name     string `json:"name,omitempty"`
	Size     int64  `json:"size,omitempty"`
}

// ---------------------------------------------------------------------------
// Agent run
// ---------------------------------------------------------------------------

// AgentDeltaKind 是文本增量的种类。
type AgentDeltaKind string

const (
	AgentDeltaAssistant AgentDeltaKind = "assistant"
	AgentDeltaReasoning AgentDeltaKind = "reasoning"
)

// AgentDeltaParams 是 agent.delta 的 payload：只承载文本增量。
type AgentDeltaParams struct {
	SessionID string         `json:"session_id,omitempty"`
	RunID     string         `json:"run_id,omitempty"`
	Kind      AgentDeltaKind `json:"kind"`
	Content   string         `json:"content"`
}

// AgentRunState 是 run 生命周期状态。
type AgentRunState string

const (
	AgentRunRunning    AgentRunState = "running"
	AgentRunRetrying   AgentRunState = "retrying"
	AgentRunCancelling AgentRunState = "cancelling"
	AgentRunDone       AgentRunState = "done"
	AgentRunFailed     AgentRunState = "failed"
	AgentRunCancelled  AgentRunState = "cancelled"
)

// AgentRunPhase 是 run 当前所处阶段。
type AgentRunPhase string

const (
	AgentRunPhaseModel   AgentRunPhase = "model"
	AgentRunPhaseTool    AgentRunPhase = "tool"
	AgentRunPhaseCompact AgentRunPhase = "compact"
	AgentRunPhaseGuard   AgentRunPhase = "guard"
	AgentRunPhaseAsk     AgentRunPhase = "ask"
	AgentRunPhaseSkill   AgentRunPhase = "skill"
)

// AgentRunParams 是 agent.run 的 payload：run 生命周期、retry、失败与恢复能力。
type AgentRunParams struct {
	SessionID  string        `json:"session_id,omitempty"`
	RunID      string        `json:"run_id,omitempty"`
	State      AgentRunState `json:"state"`
	Phase      AgentRunPhase `json:"phase,omitempty"`
	CanControl bool          `json:"can_control"`

	Message string `json:"message,omitempty"`

	Attempt   int   `json:"attempt,omitempty"`
	DelayMs   int64 `json:"delay_ms,omitempty"`
	ElapsedMs int64 `json:"elapsed_ms,omitempty"`
	BudgetMs  int64 `json:"budget_ms,omitempty"`
	// DurationMs 只在终态出现，是整个 run 的墙钟时间；nil 表示未测量，0 有效。
	DurationMs *int64 `json:"duration_ms,omitempty"`

	Error           *ModelError `json:"error,omitempty"`
	RunError        *RunError   `json:"run_error,omitempty"`
	ResumeAvailable bool        `json:"resume_available,omitempty"`
}

// ModelErrorKind 是模型请求错误的稳定分类。
type ModelErrorKind string

const (
	ModelErrorUnknown   ModelErrorKind = "unknown"
	ModelErrorHTTP      ModelErrorKind = "http"
	ModelErrorNetwork   ModelErrorKind = "network"
	ModelErrorTimeout   ModelErrorKind = "timeout"
	ModelErrorRateLimit ModelErrorKind = "rate_limit"
	ModelErrorAuth      ModelErrorKind = "auth"
	ModelErrorContext   ModelErrorKind = "context"
	ModelErrorCancelled ModelErrorKind = "cancelled"
)

// ModelError 是结构化模型错误；UI 按 kind 展示，不解析 message。
type ModelError struct {
	Kind       ModelErrorKind `json:"kind"`
	StatusCode int            `json:"status_code,omitempty"`
	Message    string         `json:"message,omitempty"`
	Retryable  bool           `json:"retryable,omitempty"`
}

// RunError 是 run 级失败的结构化原因。
type RunError struct {
	Kind    string `json:"kind,omitempty"`
	Message string `json:"message,omitempty"`
}

// SteeringState 是运行中消息的状态。
type SteeringState string

const (
	SteeringQueued   SteeringState = "queued"
	SteeringApplied  SteeringState = "applied"
	SteeringRemoved  SteeringState = "removed"
	SteeringRejected SteeringState = "rejected"
)

// SteeringMessage 是 agent.steering 的 payload。
type SteeringMessage struct {
	SessionID   string        `json:"session_id,omitempty"`
	ID          string        `json:"id"`
	RunID       string        `json:"run_id"`
	ClientMsgID string        `json:"client_msg_id,omitempty"`
	State       SteeringState `json:"state"`
	Sequence    uint64        `json:"sequence"`
	CanControl  bool          `json:"can_control"`
	Parts       []MessagePart `json:"parts,omitempty"`
}

// SendMessageParams 是 agent.sendMessage 的入参。
type SendMessageParams struct {
	ClientMsgID string        `json:"client_msg_id,omitempty"`
	Parts       []MessagePart `json:"parts,omitempty"`
}

// SteerParams 是 agent.steer 的入参。
type SteerParams struct {
	RunID       string        `json:"run_id"`
	ClientMsgID string        `json:"client_msg_id"`
	Parts       []MessagePart `json:"parts"`
}

// SteerRemoveParams 是 agent.steerRemove 的入参。
type SteerRemoveParams struct {
	RunID string `json:"run_id"`
	ID    string `json:"id"`
}

// CancelParams 是 agent.cancel 的入参。
type CancelParams struct {
	RunID string `json:"run_id,omitempty"`
}

// ResumeRunParams 是 agent.resumeRun 的入参。
type ResumeRunParams struct {
	RunID string `json:"run_id,omitempty"`
}

// UsageParams 是 agent.usage 的 payload。
type UsageParams struct {
	SessionID              string `json:"session_id,omitempty"`
	RunID                  string `json:"run_id,omitempty"`
	InputTokens            int    `json:"input_tokens"`
	OutputTokens           int    `json:"output_tokens"`
	CacheReadTokens        *int   `json:"cache_read_tokens,omitempty"`
	CacheCreationTokens    int    `json:"cache_creation_tokens,omitempty"`
	ContextTokens          int    `json:"context_tokens,omitempty"`
	EstimatedContextTokens int    `json:"estimated_context_tokens,omitempty"`
	ContextWindow          int    `json:"context_window,omitempty"`
	// DurationMs / FirstTokenMs / LastTokenMs 缺省表示未测量，0 是有效值。
	DurationMs   *int64 `json:"duration_ms,omitempty"`
	FirstTokenMs *int64 `json:"first_token_ms,omitempty"`
	LastTokenMs  *int64 `json:"last_token_ms,omitempty"`
}

// UsagePeriod 是一个统计周期。
type UsagePeriod struct {
	InputTokens         int   `json:"input_tokens"`
	OutputTokens        int   `json:"output_tokens"`
	CacheReadTokens     int   `json:"cache_read_tokens,omitempty"`
	CacheCreationTokens int   `json:"cache_creation_tokens,omitempty"`
	DurationMs          int64 `json:"duration_ms,omitempty"`
	Requests            int   `json:"requests"`
}

// ---------------------------------------------------------------------------
// Tools
// ---------------------------------------------------------------------------

// ToolStartParams 是 agent.tool_start 的 payload。
type ToolStartParams struct {
	SessionID string         `json:"session_id,omitempty"`
	RunID     string         `json:"run_id,omitempty"`
	ID        string         `json:"id"`
	Tool      string         `json:"tool"`
	Params    map[string]any `json:"params"`
	Intent    string         `json:"intent,omitempty"`
}

// ToolEndParams 是 agent.tool_end 的 payload；Result 可能被截断。
type ToolEndParams struct {
	SessionID       string `json:"session_id,omitempty"`
	RunID           string `json:"run_id,omitempty"`
	ID              string `json:"id"`
	Tool            string `json:"tool"`
	Result          string `json:"result"`
	Error           bool   `json:"error,omitempty"`
	ResultTruncated bool   `json:"result_truncated,omitempty"`
	ResultBytes     int    `json:"result_bytes,omitempty"`
	// DurationMs 是 Guard 通过后到工具返回的执行段耗时，不含审批等待；
	// nil 表示未进入执行段（如 Guard 拒绝），0 是有效值。
	DurationMs *int64         `json:"duration_ms,omitempty"`
	Metadata   map[string]any `json:"metadata,omitempty"`
}

// ToolGuardParams 是 agent.tool_guard 的 payload。
type ToolGuardParams struct {
	SessionID string `json:"session_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	ID        string `json:"id"`
	// ToolCallID 是被审批的工具调用 ID；公开 wire 用它关联时间线上的工具行。
	ToolCallID    string `json:"tool_call_id,omitempty"`
	Tool          string `json:"tool"`
	ReadOnly      bool   `json:"readonly"`
	Decision      string `json:"decision"`
	Source        string `json:"source"`
	Reason        string `json:"reason,omitempty"`
	ReviewCode    string `json:"review_code,omitempty"`
	ReviewMessage string `json:"review_message,omitempty"`
}

// ---------------------------------------------------------------------------
// Interactions
// ---------------------------------------------------------------------------

// AskUserParams 是 agent.ask_user 的 payload。
type AskUserParams struct {
	Question    string   `json:"question"`
	Options     []string `json:"options,omitempty"`
	ID          string   `json:"id"`
	SessionID   string   `json:"session_id,omitempty"`
	CanReply    bool     `json:"can_reply"`
	AllowCustom bool     `json:"allow_custom"`
}

// AskReplyParams 是 agent.askReply 的入参。
type AskReplyParams struct {
	ID     string `json:"id"`
	Answer string `json:"answer"`
}

// GuardConfirmParams 是 agent.guard_confirm 的 payload。
type GuardConfirmParams struct {
	ID            string         `json:"id"`
	ToolCallID    string         `json:"tool_call_id,omitempty"`
	Tool          string         `json:"tool"`
	Params        map[string]any `json:"params"`
	ReadOnly      bool           `json:"readonly"`
	Reason        string         `json:"reason"`
	ReviewCode    string         `json:"review_code,omitempty"`
	ReviewMessage string         `json:"review_message,omitempty"`
	SessionID     string         `json:"session_id,omitempty"`
	CanReply      bool           `json:"can_reply"`
}

// GuardReplyParams 是 agent.guardReply 的入参。
type GuardReplyParams struct {
	ID       string `json:"id"`
	Decision string `json:"decision"`
}

// InteractionResolvedParams 是 agent.interaction_resolved 的 payload。
type InteractionResolvedParams struct {
	ID        string `json:"id"`
	SessionID string `json:"session_id,omitempty"`
}

// UserMessageParams 是 session.user_message 的 payload。
type UserMessageParams struct {
	SessionID   string        `json:"session_id,omitempty"`
	RunID       string        `json:"run_id,omitempty"`
	MessageID   string        `json:"message_id,omitempty"`
	ClientMsgID string        `json:"client_msg_id,omitempty"`
	Parts       []MessagePart `json:"parts,omitempty"`
}

// ---------------------------------------------------------------------------
// Compact
// ---------------------------------------------------------------------------

// CompactKind 是压缩来源。
type CompactKind string

const (
	CompactKindTools   CompactKind = "tools"
	CompactKindHistory CompactKind = "history"
	CompactKindMixed   CompactKind = "mixed"
)

// CompactState 是 session.compact_state 的 payload。
type CompactState struct {
	SessionID        string         `json:"session_id"`
	CompactID        string         `json:"compact_id"`
	Kind             CompactKind    `json:"kind,omitempty"`
	State            string         `json:"state"`
	Wait             string         `json:"wait,omitempty"`
	PrepareElapsedMs int64          `json:"prepare_elapsed_ms,omitempty"`
	WaitElapsedMs    int64          `json:"wait_elapsed_ms,omitempty"`
	Result           *CompactResult `json:"result,omitempty"`
	Reason           string         `json:"reason,omitempty"`
	Error            string         `json:"error,omitempty"`
}

// CompactResult 是压缩采用后的空间成果。
type CompactResult struct {
	BeforeTokens  int `json:"before_tokens"`
	AfterTokens   int `json:"after_tokens"`
	ContextWindow int `json:"context_window"`
}

// CompactAccepted 是 session.compact 的同步返回。
type CompactAccepted struct {
	CompactID string `json:"compact_id"`
}

// ---------------------------------------------------------------------------
// Config / Memory / Skill / MCP
// ---------------------------------------------------------------------------

// ConfigModel 是模型配置条目。
type ConfigModel struct {
	Provider        string         `json:"provider"`
	Protocol        string         `json:"protocol"`
	AuthMode        string         `json:"auth_mode"`
	Model           string         `json:"model"`
	BaseURL         string         `json:"base_url"`
	ContextWindow   int            `json:"context_window"`
	MaxOutputTokens int            `json:"max_output_tokens"`
	Strengths       []string       `json:"strengths"`
	SubtaskFor      []string       `json:"subtask_for"`
	Reasoning       map[string]any `json:"reasoning"`
	// Temperature 为 nil 表示未配置（快照里的 null）；upsert 时显式 null 清空、省略保持原值。
	Temperature *float64 `json:"temperature"`
	HasAPIKey   bool     `json:"has_api_key,omitempty"`
	APIKeyHint  string   `json:"api_key_hint,omitempty"`
}

// ConfigParams 是 config.get 的返回与 config.state 的 payload。
type ConfigParams struct {
	Models      []ConfigModel `json:"models"`
	ActiveModel string        `json:"active_model"`
	Locale      string        `json:"locale,omitempty"`
	Theme       string        `json:"theme,omitempty"`
	GuardMode   string        `json:"guard_mode,omitempty"`
	Workspace   string        `json:"workspace,omitempty"`
}

// ConfigModelInput 只发送本次编辑的字段；响应中的凭据状态与未编辑的配置不能回写。
type ConfigModelInput struct {
	Provider        string `json:"provider"`
	Model           string `json:"model"`
	Protocol        string `json:"protocol,omitempty"`
	AuthMode        string `json:"auth_mode,omitempty"`
	BaseURL         string `json:"base_url,omitempty"`
	ContextWindow   int    `json:"context_window,omitempty"`
	MaxOutputTokens int    `json:"max_output_tokens,omitempty"`
	// Temperature 只在用户填写时发送；nil 省略，保持 Runtime 原值。
	Temperature *float64       `json:"temperature,omitempty"`
	Strengths   *[]string      `json:"strengths,omitempty"`
	SubtaskFor  *[]string      `json:"subtask_for,omitempty"`
	Reasoning   map[string]any `json:"reasoning,omitempty"`
}

// ConfigSetParams 是 config.set 的入参；Action 选择操作。
type ConfigSetParams struct {
	Action       string            `json:"action"`
	Model        *ConfigModelInput `json:"model,omitempty"`
	ModelRef     string            `json:"model_ref,omitempty"`
	ActiveModel  string            `json:"active_model,omitempty"`
	APIKey       string            `json:"api_key,omitempty"`
	DeleteAPIKey bool              `json:"delete_api_key,omitempty"`
	Locale       string            `json:"locale,omitempty"`
	Theme        string            `json:"theme,omitempty"`
	GuardMode    string            `json:"guard_mode,omitempty"`
	Workspace    *string           `json:"workspace,omitempty"`
}

// ConfigSetAction 是 config.set 的操作名。
const (
	ConfigActionUpsertModel   = "upsert_model"
	ConfigActionDeleteModel   = "delete_model"
	ConfigActionActivate      = "activate_model"
	ConfigActionUpdateGeneral = "update_general"
)

// DiscoverModelsParams 是 config.discoverModels 的入参。
type DiscoverModelsParams struct {
	Provider string `json:"provider"`
}

// ModelsResultParams 是 config.models_result 的 payload。
type ModelsResultParams struct {
	Provider     string   `json:"provider"`
	Models       []string `json:"models,omitempty"`
	ErrorMessage string   `json:"error_message,omitempty"`
}

// MemoryItem 是一条记忆条目。
type MemoryItem struct {
	ID       string   `json:"id"`
	Content  string   `json:"content"`
	Kind     string   `json:"kind"`
	Tags     []string `json:"tags,omitempty"`
	Priority int      `json:"priority"`
	IsCore   bool     `json:"is_core"`
}

// MemoryStateParams 是 memory.state 的 payload。
type MemoryStateParams struct {
	Memories []MemoryItem `json:"memories"`
}

// SkillInfo 是一个 Skill 条目。
type SkillInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Scope       string   `json:"scope"`
	CanToggle   bool     `json:"can_toggle"`
	Enabled     bool     `json:"enabled"`
	Valid       bool     `json:"valid"`
	Reasons     []string `json:"reasons,omitempty"`
	Path        string   `json:"path,omitempty"`
	Error       string   `json:"error,omitempty"`
}

// SkillListResult 是 skill.list 的返回。
type SkillListResult struct {
	Skills []SkillInfo `json:"skills"`
}

// MCPServerState 是 MCP server 状态；只有 active 的工具进入 Tool Catalog。
type MCPServerState string

const (
	MCPServerDisabled MCPServerState = "disabled"
	MCPServerStarting MCPServerState = "starting"
	MCPServerActive   MCPServerState = "active"
	MCPServerError    MCPServerState = "error"
)

// MCPServerInfo 是一个 MCP server 条目。
type MCPServerInfo struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Transport string         `json:"transport,omitempty"`
	Command   string         `json:"command,omitempty"`
	State     MCPServerState `json:"state"`
	ToolCount int            `json:"tool_count"`
	Error     string         `json:"error,omitempty"`
}

// MCPUpdatedParams 是 mcp.updated 的 payload；按 server.id 覆盖本地快照。
type MCPUpdatedParams struct {
	Server MCPServerInfo `json:"server"`
}

// MCPListResult 是 mcp.list 的返回。
type MCPListResult struct {
	Servers []MCPServerInfo `json:"servers"`
}

// ---------------------------------------------------------------------------
// Daemon
// ---------------------------------------------------------------------------

// DaemonRuntimeState 是 daemon 生命周期状态。
type DaemonRuntimeState string

const (
	DaemonStarting DaemonRuntimeState = "starting"
	DaemonReady    DaemonRuntimeState = "ready"
	DaemonStopping DaemonRuntimeState = "stopping"
)

// MemoryStats 是 daemon.status 的记忆统计。
type MemoryStats struct {
	Active int `json:"active"`
	Core   int `json:"core"`
	Queued int `json:"queued"`
}

// SessionStats 是 daemon.status 的会话统计。
type SessionStats struct {
	Active    int    `json:"active"`
	Completed int    `json:"completed"`
	LastID    string `json:"last_id,omitempty"`
}

// DaemonStatusResult 是 daemon.status 的返回。
type DaemonStatusResult struct {
	State         DaemonRuntimeState `json:"state"`
	PID           int                `json:"pid"`
	Uptime        string             `json:"uptime"`
	Connections   int                `json:"connections"`
	TCPEndpoint   string             `json:"tcp_endpoint,omitempty"`
	Triggers      int                `json:"triggers"`
	AgentStatus   string             `json:"agent_status"`
	Provider      string             `json:"provider,omitempty"`
	Model         string             `json:"model,omitempty"`
	ContextTokens int                `json:"context_tokens,omitempty"`
	ContextWindow int                `json:"context_window,omitempty"`
	Memory        *MemoryStats       `json:"memory,omitempty"`
	Sessions      *SessionStats      `json:"sessions,omitempty"`
	UsageToday    *UsagePeriod       `json:"usage_today,omitempty"`
}

// 附件来源类型，与 Runtime 的 model.MediaKind 一致。
const (
	AttachmentKindPath       = "path"
	AttachmentKindURL        = "url"
	AttachmentKindAttachment = "attachment"
)

// ---------------------------------------------------------------------------
// Memory / Skill / MCP 操作
// ---------------------------------------------------------------------------

// MemoryListResult 是 memory.list 的返回。
type MemoryListResult struct {
	Memories []MemoryItem `json:"memories"`
}

// MemoryDeleteParams 是 memory.delete 的入参。
type MemoryDeleteParams struct {
	ID string `json:"id"`
}

// MemoryDeleteResult 是 memory.delete 的返回。
type MemoryDeleteResult struct {
	Deleted bool `json:"deleted"`
}

// SkillLoadParams 是会话范围的 skill.load 通知，不包含 session 或调用 ID。
type SkillLoadParams struct {
	Name   string `json:"name"`
	Status string `json:"status,omitempty"`
}

// SkillSetParams 是 skill.set 的入参。
type SkillSetParams struct {
	Name    string `json:"name"`
	Scope   string `json:"scope,omitempty"`
	Enabled bool   `json:"enabled"`
}

// SkillSetResult 是 skill.set 的返回。
type SkillSetResult struct {
	Skills []SkillInfo `json:"skills,omitempty"`
}

// MCPSetParams 是 mcp.toggle 的入参。
type MCPSetParams struct {
	Name   string `json:"name"`
	Active bool   `json:"active"`
}
