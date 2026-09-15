/**
 * 模型表单草稿：表单字段 ↔ ConfigModel 的转换与提交 payload 构造。
 * 与组件分离，便于单测（无 React 依赖）。
 */

import type { ConfigModel } from "../../lib/runtimeBridge";

export type ModelDraft = {
  provider: string;
  protocol: string;
  auth_mode: string;
  model: string;
  base_url: string;
  context_window: string;
  max_output_tokens: string;
  api_key: string;
  strengths: string;
  subtask_for: string;
};

export const EMPTY_DRAFT: ModelDraft = {
  provider: "",
  protocol: "openai_chat",
  auth_mode: "default",
  model: "",
  base_url: "",
  context_window: "",
  max_output_tokens: "",
  api_key: "",
  strengths: "",
  subtask_for: "",
};

export const PROTOCOLS = [
  "openai_chat",
  "openai_responses",
  "anthropic",
  "ollama",
  "gemini",
];

/** 模型引用：`provider/model`，用于列表 key 与激活。 */
export function modelRef(model: ConfigModel) {
  return `${model.provider}/${model.model}`;
}

/** 由已配置模型生成编辑草稿（API key 不回填，只显示脱敏提示）。 */
export function fromModel(model: ConfigModel): ModelDraft {
  return {
    provider: model.provider,
    protocol: model.protocol,
    auth_mode: model.auth_mode ?? "default",
    model: model.model,
    base_url: model.base_url ?? "",
    context_window: model.context_window ? String(model.context_window) : "",
    max_output_tokens: model.max_output_tokens
      ? String(model.max_output_tokens)
      : "",
    api_key: "",
    strengths: (model.strengths ?? []).join(", "),
    subtask_for: (model.subtask_for ?? []).join(", "),
  };
}

/** 逗号分隔字段 → 去空数组；空串返回 undefined（协议省略该字段）。 */
function splitList(value: string) {
  return value
    ? value
        .split(",")
        .map((item) => item.trim())
        .filter(Boolean)
    : undefined;
}

/** 草稿 → config.set(upsert_model) 的模型 payload。 */
export function draftToModel(draft: ModelDraft): ConfigModel {
  const payload: ConfigModel = {
    provider: draft.provider.trim(),
    protocol: draft.protocol,
    model: draft.model.trim(),
    base_url: draft.base_url.trim(),
    context_window: draft.context_window
      ? Number(draft.context_window)
      : undefined,
    max_output_tokens: draft.max_output_tokens
      ? Number(draft.max_output_tokens)
      : undefined,
    strengths: splitList(draft.strengths),
    subtask_for: splitList(draft.subtask_for),
  };
  // auth_mode 只在非默认时发送（协议 §8：feature 缺失时隐藏对应 UI）。
  if (draft.auth_mode !== "default") {
    payload.auth_mode = draft.auth_mode;
  }
  return payload;
}
