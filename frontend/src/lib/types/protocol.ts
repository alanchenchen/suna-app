/**
 * 协议方法表与通知表：method 的参数 / 结果形状与 notification 的 payload 形状。
 * 与 Suna Runtime docs/protocol 的方法参考和通知清单对齐。
 */

import type { MessagePart } from "./core";
import type { SessionInfo, SessionSnapshot, SteeringMessage } from "./session";
import type {
  AgentRunEvent,
  AgentUsageEvent,
  AskUserEvent,
  CompactResultEvent,
  GuardConfirmEvent,
  ToolEndEvent,
  ToolGuardEvent,
  ToolStartEvent,
} from "./events";
import type {
  ConfigSetParams,
  MCPServerInfo,
  MemoryItem,
  ModelsDiscoveryResult,
  RuntimeConfig,
  SkillInfo,
  UsagePeriod,
} from "./config";

export type RuntimeBridgeMethods = {
  "session.list": {
    params: { cwd?: string; active_only?: boolean };
    result: { sessions: SessionInfo[] };
  };
  "session.create": {
    params: { cwd: string; title?: string };
    result: SessionSnapshot;
  };
  "session.attach": {
    params: { session_id: string; require_active?: boolean };
    result: SessionSnapshot;
  };
  "session.detach": {
    params: Record<string, never>;
    result: { status: "detached" };
  };
  "session.update": {
    params: {
      session_id: string;
      title?: string | null;
      model_ref?: string | null;
    };
    result: SessionSnapshot;
  };
  "session.delete": {
    params: { session_id: string };
    result: { deleted: boolean };
  };
  "session.compact": {
    params: Record<string, never>;
    result: { status: "processing" };
  };
  "session.usage": {
    params: Record<string, never>;
    result: { today: UsagePeriod; week: UsagePeriod; month: UsagePeriod };
  };
  "agent.sendMessage": {
    params: { client_msg_id?: string; parts: MessagePart[] };
    result: { status: "processing" };
  };
  "agent.steer": {
    params: { run_id: string; client_msg_id: string; parts: MessagePart[] };
    result: { message: SteeringMessage };
  };
  "agent.steerRemove": {
    params: { run_id: string; id: string };
    result: { message: SteeringMessage };
  };
  "agent.resumeRun": {
    params: Record<string, never>;
    result: { status: "processing" };
  };
  "agent.cancel": {
    params: Record<string, never>;
    result: { status: "cancelling" };
  };
  "agent.askReply": {
    params: { id: string; answer: string };
    result: { status: "ok" };
  };
  "agent.guardReply": {
    params: { id: string; decision: "approve" | "reject" };
    result: { status: "ok" };
  };
  "config.get": { params: Record<string, never>; result: RuntimeConfig };
  "config.set": { params: ConfigSetParams; result: RuntimeConfig };
  "config.discoverModels": {
    params: { provider: string };
    result: { status: "processing" };
  };
  "memory.list": {
    params: Record<string, never>;
    result: { memories: MemoryItem[] };
  };
  "memory.delete": { params: { id: string }; result: { deleted: boolean } };
  "memory.clear": {
    params: Record<string, never>;
    result: { deleted_count: number };
  };
  "skill.list": {
    params: Record<string, never>;
    result: { skills: SkillInfo[] };
  };
  "skill.set": {
    params: { name: string; scope?: string; enabled: boolean };
    result: { status: string };
  };
  "mcp.list": {
    params: Record<string, never>;
    result: { servers: MCPServerInfo[] };
  };
  "mcp.toggle": {
    params: { name: string; active: boolean };
    result: { status: string };
  };
  "mcp.reload": { params: { name: string }; result: { status: string } };
  "daemon.status": {
    params: Record<string, never>;
    result: {
      state: string;
      pid?: number;
      uptime?: string;
      connections?: number;
      tcp_endpoint?: string;
      triggers?: number;
      agent_status?: string;
      provider?: string;
      model?: string;
      context_tokens?: number;
      context_window?: number;
      usage_today?: UsagePeriod;
    };
  };
};
export type RuntimeBridgeMethod = keyof RuntimeBridgeMethods;
export type RuntimeBridgeParams<M extends RuntimeBridgeMethod> =
  RuntimeBridgeMethods[M]["params"];
export type RuntimeBridgeResult<M extends RuntimeBridgeMethod> =
  RuntimeBridgeMethods[M]["result"];

export type RuntimeNotifications = {
  "agent.delta": {
    session_id?: string;
    run_id?: string;
    kind: "assistant" | "reasoning";
    content: string;
  };
  "agent.run": AgentRunEvent;
  "agent.usage": AgentUsageEvent;
  "agent.tool_start": ToolStartEvent;
  "agent.tool_guard": ToolGuardEvent;
  "agent.tool_end": ToolEndEvent;
  "agent.ask_user": AskUserEvent;
  "agent.guard_confirm": GuardConfirmEvent;
  /** daemon 直接以 SteeringMessage 作为 params 下发（非包裹对象）。 */
  "agent.steering": SteeringMessage;
  "agent.interaction_resolved": { id: string; session_id?: string };
  "session.user_message": {
    session_id?: string;
    run_id?: string;
    message_id?: string;
    client_msg_id?: string;
    parts?: MessagePart[];
  };
  "session.updated": { session: SessionInfo };
  "session.compact_result": CompactResultEvent;
  "config.state": RuntimeConfig;
  "config.models_result": ModelsDiscoveryResult;
  "memory.state": { memories: MemoryItem[] };
  "mcp.updated": { server: MCPServerInfo };
  "skill.load": { name: string; status?: string };
  "skill.review": {
    name: string;
    status?: string;
    review?: string;
    error?: string;
  };
};
export type RuntimeNotificationMethod = keyof RuntimeNotifications;
export type RuntimeNotification = {
  [M in RuntimeNotificationMethod]: {
    method: M;
    params: RuntimeNotifications[M];
  };
}[RuntimeNotificationMethod];
