/**
 * 会话与快照类型：会话元信息、快照消息、工具摘要、当前 run 与引导消息。
 */

import type { MessagePart } from "./core";

export type SessionStatus = "idle" | "running" | "waiting" | "compacting";
export type SessionInfo = {
  id: string;
  title?: string;
  cwd: string;
  model_ref?: string;
  message_count: number;
  created_at: string;
  updated_at: string;
  last_attached_at?: string;
  status: SessionStatus;
  client_count: number;
};

/**
 * 快照消息：role 表达对话结构（谁说的），kind 表达消息性质。
 * kind=media 是媒体引用摘要（如 [image: name, mime, size, source=...]），
 * 由 Runtime 确定性生成并标记，UI 应展示为媒体样式而非普通对话文本。
 */
export type SnapshotMessage = {
  role: string;
  content: string;
  kind?: "text" | "media";
};
export type ToolSummaryItem = {
  tool: string;
  status: string;
  summary?: string;
};
export type ToolSummary = {
  total: number;
  success: number;
  failed: number;
  changes?: { tool: string; count: number }[];
  failures?: ToolSummaryItem[];
  recent?: ToolSummaryItem[];
  omitted?: number;
};
export type CurrentRun = {
  /** Present for an active run; used to reject notifications from a prior attach. */
  run_id?: string;
  status: SessionStatus;
  phase?: "model" | "tool" | "compact" | "guard" | "ask" | "skill";
  assistant_buffer?: string;
  reasoning_buffer?: string;
  waiting_type?: "ask" | "guard";
  can_control: boolean;
  /** 已接受但尚未应用的运行中引导消息（attach 恢复用，按 sequence 显示）。 */
  pending_steering?: SteeringMessage[];
};
export type SessionSnapshot = {
  session: SessionInfo;
  messages?: SnapshotMessage[];
  compacted?: boolean;
  tool_summary?: ToolSummary;
  current_run?: CurrentRun;
};

export type SteeringState = "queued" | "applied" | "removed" | "rejected";
export type SteeringMessage = {
  session_id?: string;
  id: string;
  run_id: string;
  client_msg_id?: string;
  state: SteeringState;
  sequence: number;
  can_control: boolean;
  parts: MessagePart[];
};
