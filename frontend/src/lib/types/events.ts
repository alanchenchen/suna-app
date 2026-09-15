/**
 * 事件与时间线片段类型：run 状态、用量、工具生命周期、交互（ask / guard）与压缩结果。
 * FlowSegment 描述时间线中按真实到达顺序排列的一段叙事。
 */

import type { JSONRecord } from "./core";

export type ModelError = {
  kind: "unknown" | "http" | "network" | "cancelled" | "internal";
  message: string;
  status_code?: number;
  code?: string;
  type?: string;
  provider?: string;
  model?: string;
};
export type RunError = {
  kind: "no_model_configured" | "session_model_unavailable";
  model_ref?: string;
};
export type AgentRunEvent = {
  session_id?: string;
  run_id?: string;
  /** cancelling 是非终态：daemon 已接受取消，run 仍在收尾，can_control=false。 */
  state:
    "running" | "retrying" | "cancelling" | "done" | "failed" | "cancelled";
  phase?: "model" | "tool" | "compact" | "guard" | "ask" | "skill";
  can_control: boolean;
  message?: string;
  attempt?: number;
  max_attempts?: number;
  delay_ms?: number;
  error?: ModelError;
  run_error?: RunError;
  resume_available?: boolean;
};
/** run 终态：flow 中的注入消息不再新增，后续 user_message 走快照 append。 */
export function isTerminalRun(
  state: AgentRunEvent["state"] | undefined,
): boolean {
  return state === "done" || state === "failed" || state === "cancelled";
}
export type AgentUsageEvent = {
  session_id?: string;
  run_id?: string;
  input_tokens: number;
  output_tokens: number;
  cache_read_tokens?: number;
  cache_creation_tokens?: number;
  context_tokens?: number;
  estimated_context_tokens?: number;
  context_window?: number;
  duration_ms?: number;
  tokens_per_sec?: number;
};
export type ToolStartEvent = {
  session_id?: string;
  id: string;
  tool: string;
  params: JSONRecord;
  intent?: string;
};
export type ToolGuardEvent = {
  session_id?: string;
  tool_call_id: string;
  tool: string;
  /** Guard 重构后：readonly 二元判定替代旧 risk 等级（Runtime 0.5+）。 */
  readonly: boolean;
  decision: string;
  source: string;
  reason?: string;
  review_code?: string;
  review_message?: string;
};
export type ToolEndEvent = {
  session_id?: string;
  id: string;
  tool: string;
  result: string;
  error?: boolean;
  result_truncated?: boolean;
  result_bytes?: number;
  metadata?: JSONRecord;
};
/**
 * 一次工具调用的完整生命周期记录，按执行顺序追加到时间线。
 * 由 tool_start / tool_guard / tool_end 三个事件渐进更新。
 */
export type ToolFlowItem = {
  id: string;
  tool: string;
  intent?: string;
  params?: JSONRecord;
  status: "running" | "guard" | "success" | "failed";
  result?: string;
  resultTruncated?: boolean;
  error?: boolean;
  /** 工具执行耗时（毫秒，前端本地计时 tool_start→tool_end）。 */
  durationMs?: number;
  /** 工具开始时间戳（仅前端计时用，不渲染）。 */
  startedAt?: number;
};
/** Skill 加载/校验状态行：由 skill.load / skill.review 通知驱动。 */
export type SkillFlowItem = {
  name: string;
  status: "loading" | "loaded" | "reviewing" | "done" | "error";
  /** review 结论或错误信息（展示时截断）。 */
  detail?: string;
};
/**
 * 时间线中的一段叙事：思考 / 回复 / 工具 / 技能 / 轮次耗时，按真实到达顺序排列。
 * reasoning 与 assistant 是流式累积段（done 表示该段已结束），
 * tool 是工具调用生命周期记录，skill 是 Skill 加载/校验状态，
 * turnDuration 是 run 终态后的轮次耗时行（模仿 TUI 的“已工作”收尾）。
 */
export type FlowSegment =
  | { kind: "reasoning"; id: number; text: string; done: boolean }
  | { kind: "assistant"; id: number; text: string; done: boolean }
  | { kind: "user"; id: number; text: string }
  | { kind: "tool"; item: ToolFlowItem }
  | { kind: "skill"; item: SkillFlowItem }
  | { kind: "subtask"; item: SubtaskFlowItem }
  | { kind: "turnDuration"; id: number; durationMs: number; endedAt: number };

/**
 * 子任务（spawn）组：suna 把子任务内工具事件的 id 命名为
 * `spawn:<spawnID>:<toolID>`，前端据此把属于同一 spawn 的工具
 * 聚合为一个可折叠组，而不是拍平在主时间线（设计 §7.3）。
 * 组状态由 spawn 工具自身的 tool_end 结算。
 */
export type SubtaskFlowItem = {
  /** spawn 工具的 tool_call_id（即 spawnID）。 */
  id: string;
  /** 子任务目标（来自 spawn params.task / intent）。 */
  task?: string;
  /** 子任务模型 ref（来自 spawn params.model，协议必传）。 */
  model?: string;
  /** 子任务被授予的工具名清单（来自 spawn params.tools）。 */
  grantedTools?: string[];
  status: "running" | "success" | "failed";
  /** 组内工具执行记录（按到达顺序）。 */
  tools: ToolFlowItem[];
  /** spawn 返回的结果摘要。 */
  result?: string;
  error?: boolean;
};

export type AskUserEvent = {
  question: string;
  options?: string[];
  id: string;
  session_id?: string;
  can_reply: boolean;
  allow_custom: boolean;
};
export type GuardConfirmEvent = {
  id: string;
  tool_call_id?: string;
  tool: string;
  params: JSONRecord;
  /** Guard 重构后：readonly 二元判定替代旧 risk 等级（Runtime 0.5+）。 */
  readonly: boolean;
  reason: string;
  review_code?: string;
  review_message?: string;
  session_id?: string;
  can_reply: boolean;
};
export type CompactResultEvent = {
  session_id?: string;
  /** 压缩进行中（running=true 时其余字段可省略）。 */
  before_tokens?: number;
  after_tokens?: number;
  context_window?: number;
  turns_compressed?: number;
  summary_tokens?: number;
  truncated_outputs?: number;
  noop?: boolean;
  running?: boolean;
  error?: string;
};
