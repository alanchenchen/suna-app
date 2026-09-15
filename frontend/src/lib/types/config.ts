/**
 * 配置与资源类型：模型配置、Runtime 配置、用量周期、记忆 / Skill / MCP 条目。
 */

import type { JSONRecord } from "./core";

export type UsagePeriod = {
  input_tokens: number;
  output_tokens: number;
  requests: number;
};
export type ConfigModel = {
  provider: string;
  protocol: string;
  /** 认证方式：default / bearer / both（由 catalog.features 控制 UI 可见性）。 */
  auth_mode?: string;
  model: string;
  base_url?: string;
  context_window?: number;
  max_output_tokens?: number;
  strengths?: string[];
  subtask_for?: string[];
  reasoning?: JSONRecord;
  has_api_key?: boolean;
  /** 脱敏后的 key 提示（如 sk-••••abcd），只用于展示，不得回写。 */
  api_key_hint?: string;
};
export type RuntimeConfig = {
  models: ConfigModel[];
  active_model: string;
  locale?: string;
  theme?: string;
  guard_mode?: string;
  workspace?: string;
};
export type ConfigSetParams = {
  action: "upsert_model" | "delete_model" | "activate_model" | "update_general";
  model?: ConfigModel;
  model_ref?: string;
  active_model?: string;
  api_key?: string;
  delete_api_key?: boolean;
  locale?: string;
  theme?: string;
  guard_mode?: string;
  workspace?: string | null;
};
/** config.discoverModels 异步结果：models_result 通知（模型 ID 列表，不含凭据）。 */
export type ModelsDiscoveryResult = {
  provider: string;
  models?: string[];
  error_message?: string;
};
export type MemoryItem = {
  id: string;
  content: string;
  kind: string;
  tags?: string[];
  priority: number;
  is_core: boolean;
};
export type SkillInfo = {
  name: string;
  description?: string;
  /** 0.5 起引入：global / project；项目 Skill 用精确 path 区分。 */
  scope?: string;
  /** 0.5 起：是否允许 UI 切换开关（项目 Skill 可能不可切换）。 */
  can_toggle?: boolean;
  enabled: boolean;
  valid: boolean;
  reasons?: string[];
  path?: string;
  error?: string;
};
export type MCPServerInfo = {
  id?: string;
  name: string;
  transport?: string;
  command?: string;
  /** 0.4 起由 Runtime 报告的状态机：disabled / starting / active / error。 */
  state?: "disabled" | "starting" | "active" | "error";
  active: boolean;
  configured: boolean;
  tool_count: number;
  error?: string;
};
