import { describe, expect, it } from "vitest";

import type { ConfigModel } from "../../lib/runtimeBridge";
import { EMPTY_DRAFT, draftToModel, fromModel, modelRef } from "./modelDraft";

const MODEL: ConfigModel = {
  provider: "example-provider",
  protocol: "openai_chat",
  model: "example-model",
  base_url: "https://api.example.com",
  context_window: 128000,
  max_output_tokens: 8192,
  strengths: ["code", "reasoning"],
  subtask_for: ["example-model"],
};

describe("modelRef", () => {
  it("拼接 provider/model", () => {
    expect(modelRef(MODEL)).toBe("example-provider/example-model");
  });
});

describe("fromModel", () => {
  it("数字字段转字符串，列表字段转逗号分隔", () => {
    const draft = fromModel(MODEL);
    expect(draft.context_window).toBe("128000");
    expect(draft.max_output_tokens).toBe("8192");
    expect(draft.strengths).toBe("code, reasoning");
    expect(draft.subtask_for).toBe("example-model");
  });

  it("不回填 API key（只显示脱敏提示）", () => {
    expect(fromModel(MODEL).api_key).toBe("");
  });

  it("缺失字段回落为空串与默认 auth_mode", () => {
    const draft = fromModel({ provider: "p", protocol: "ollama", model: "m" });
    expect(draft.base_url).toBe("");
    expect(draft.context_window).toBe("");
    expect(draft.auth_mode).toBe("default");
  });
});

describe("draftToModel", () => {
  it("trim 文本字段并解析数字", () => {
    const model = draftToModel({
      ...EMPTY_DRAFT,
      provider: "  example-provider  ",
      model: "  example-model ",
      base_url: " https://api.example.com ",
      context_window: "128000",
    });
    expect(model.provider).toBe("example-provider");
    expect(model.model).toBe("example-model");
    expect(model.base_url).toBe("https://api.example.com");
    expect(model.context_window).toBe(128000);
  });

  it("逗号分隔字段去空并 trim；空串省略", () => {
    const model = draftToModel({
      ...EMPTY_DRAFT,
      strengths: " code , reasoning ,, ",
      subtask_for: "",
    });
    expect(model.strengths).toEqual(["code", "reasoning"]);
    expect(model.subtask_for).toBeUndefined();
  });

  it("默认 auth_mode 不写入 payload（协议 §8）", () => {
    expect(draftToModel(EMPTY_DRAFT).auth_mode).toBeUndefined();
    expect(
      draftToModel({ ...EMPTY_DRAFT, auth_mode: "bearer" }).auth_mode,
    ).toBe("bearer");
  });
});
