import { describe, expect, it } from "vitest";

import type { ToolFlowItem } from "../../lib/runtimeBridge";
import { formatDuration, formatTurnDuration, toolTarget } from "./toolSummary";

function item(overrides: Partial<ToolFlowItem> = {}): ToolFlowItem {
  return { id: "t1", tool: "read", status: "success", ...overrides };
}

describe("formatDuration", () => {
  it("未提供耗时返回 undefined", () => {
    expect(formatDuration(undefined)).toBeUndefined();
  });

  it("不足 1 秒显示毫秒，超过显示一位小数秒", () => {
    expect(formatDuration(450)).toBe("450ms");
    expect(formatDuration(1500)).toBe("1.5s");
  });
});

describe("formatTurnDuration", () => {
  it("按量级选择精度（与 TUI FormatCompactDuration 一致）", () => {
    expect(formatTurnDuration(0)).toBe("<1ms");
    expect(formatTurnDuration(450)).toBe("450ms");
    expect(formatTurnDuration(1500)).toBe("1.5s");
    expect(formatTurnDuration(15_000)).toBe("15s");
  });

  it("分钟/小时自然进位", () => {
    expect(formatTurnDuration(83_000)).toBe("1m23s");
    expect(formatTurnDuration(3_725_000)).toBe("1h2m5s");
  });
});

describe("toolTarget", () => {
  it("优先 intent", () => {
    expect(toolTarget(item({ intent: "读取配置" }))).toBe("读取配置");
  });

  it("无 intent 时取 params 的路径 / 命令", () => {
    expect(toolTarget(item({ params: { path: "src/App.tsx" } }))).toBe(
      "src/App.tsx",
    );
    expect(toolTarget(item({ params: { command: "pnpm test" } }))).toBe(
      "pnpm test",
    );
  });

  it("无可用字段返回 undefined", () => {
    expect(toolTarget(item({ params: {} }))).toBeUndefined();
  });
});
