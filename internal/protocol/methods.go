// Package protocol：公开 method 与 notification 名称。
//
// 名称是 Runtime 对外契约的一部分（docs/protocol.md），App 不得使用未列出的
// 私有方法。调用前必须用 runtime.hello 的 catalog 校验，不得按版本号猜测。
package protocol

// Methods 是 App 使用的公开 method 名称。
const (
	MethodRuntimeHello     = "runtime.hello"
	MethodAgentSendMessage = "agent.sendMessage"
	MethodAgentSteer       = "agent.steer"
	MethodAgentSteerRemove = "agent.steerRemove"
	MethodAgentResumeRun   = "agent.resumeRun"
	MethodAgentCancel      = "agent.cancel"
	MethodAgentAskReply    = "agent.askReply"
	MethodAgentGuardReply  = "agent.guardReply"
	MethodSessionList      = "session.list"
	MethodSessionCreate    = "session.create"
	MethodSessionAttach    = "session.attach"
	MethodSessionDetach    = "session.detach"
	MethodSessionUpdate    = "session.update"
	MethodSessionDelete    = "session.delete"
	MethodSessionCompact   = "session.compact"
	MethodConfigGet        = "config.get"
	MethodConfigSet        = "config.set"
	MethodConfigDiscover   = "config.discoverModels"
	MethodDaemonStatus     = "daemon.status"
	MethodMemoryList       = "memory.list"
	MethodMemoryDelete     = "memory.delete"
	MethodMemoryClear      = "memory.clear"
	MethodSkillList        = "skill.list"
	MethodSkillSet         = "skill.set"
	MethodMCPList          = "mcp.list"
	MethodMCPToggle        = "mcp.toggle"
	MethodMCPReload        = "mcp.reload"
)

// Notifications 是 App 消费的公开 notification 名称。
const (
	NotifyAgentDelta               = "agent.delta"
	NotifyAgentRun                 = "agent.run"
	NotifyAgentSteering            = "agent.steering"
	NotifyAgentUsage               = "agent.usage"
	NotifyAgentToolStart           = "agent.tool_start"
	NotifyAgentToolGuard           = "agent.tool_guard"
	NotifyAgentToolEnd             = "agent.tool_end"
	NotifyAgentAskUser             = "agent.ask_user"
	NotifyAgentGuardConfirm        = "agent.guard_confirm"
	NotifyAgentInteractionResolved = "agent.interaction_resolved"
	NotifySessionUserMessage       = "session.user_message"
	NotifySessionUpdated           = "session.updated"
	NotifySessionDeleted           = "session.deleted"
	NotifySessionCompactState      = "session.compact_state"
	NotifyConfigState              = "config.state"
	NotifyConfigModelsResult       = "config.models_result"
	NotifyMemoryState              = "memory.state"
	NotifyMCPUpdated               = "mcp.updated"
	NotifySkillLoad                = "skill.load"
	NotifySkillReview              = "skill.review"
)

// RequiredMethods 是 App 正常工作必需的最小方法集。
// runtime.hello 的 catalog 缺失任一方法即判定 protocol 不兼容，必须清晰失败。
var RequiredMethods = []string{
	MethodSessionList,
	MethodSessionAttach,
	MethodSessionCreate,
	MethodAgentSendMessage,
}
