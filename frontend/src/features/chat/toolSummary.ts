/**
 * 工具卡片的纯格式化 / 判定逻辑：耗时格式化、目标摘要、exec 形态识别。
 * 与组件分离，便于单测（无 React 依赖）。
 */

import type { ToolFlowItem } from "../../lib/runtimeBridge";

/** 格式化工具耗时：不足 1 秒显示毫秒，超过显示秒（一位小数）。 */
export function formatDuration(ms?: number) {
  if (ms == null) return undefined;
  if (ms < 1000) return `${ms}ms`;
  return `${(ms / 1000).toFixed(1)}s`;
}

/**
 * 紧凑轮次耗时（与 TUI FormatCompactDuration 一致）：
 * <1ms → “<1ms”，<1s → 毫秒，<10s → 一位小数秒，≥10s → 取整秒
 * （分钟/小时自然进位，如 1m23s / 2m5s）。
 */
export function formatTurnDuration(ms: number) {
  if (ms < 1) return "<1ms";
  if (ms < 1000) return `${Math.round(ms)}ms`;
  if (ms < 10_000) return `${(ms / 1000).toFixed(1)}s`;
  const total = Math.round(ms / 1000);
  const hours = Math.floor(total / 3600);
  const minutes = Math.floor((total % 3600) / 60);
  const seconds = total % 60;
  if (hours > 0) return `${hours}h${minutes}m${seconds}s`;
  if (minutes > 0) return `${minutes}m${seconds}s`;
  return `${seconds}s`;
}

/** 工具行折叠态的目标摘要：优先 intent，其次 params 里的路径/命令。 */
export function toolTarget(item: ToolFlowItem) {
  if (item.intent) return item.intent;
  const params = item.params ?? {};
  const candidates = [params.path, params.command, params.url, params.pattern];
  const found = candidates.find((value) => typeof value === "string" && value);
  return typeof found === "string" ? found : undefined;
}

/** exec 工具形态：前台 run / 后台启动 / 查询 job / 停止 job。
 * 协议语义（Runtime exec_schema）：background=true 启动后台 job；
 * action=status/stop 管理 job（需 job_id）；省略 action 即前台 run。
 * 前台 run 是多数场景，不标徽章保持安静；后台/管理操作是少数且
 * 语义完全不同，必须一眼区分。 */
export function execMode(
  item: ToolFlowItem,
): "foreground" | "background" | "status" | "stop" {
  if (item.tool !== "exec") return "foreground";
  const params = item.params ?? {};
  const action = typeof params.action === "string" ? params.action : "";
  if (action === "status") return "status";
  if (action === "stop") return "stop";
  return params.background === true ? "background" : "foreground";
}

/** 从 exec 后台启动的 result 提取 job_id（"Exec started background job <id>."）。 */
export function execJobId(item: ToolFlowItem): string | undefined {
  const match = item.result?.match(/^Exec started background job (\S+)\./);
  return match?.[1];
}
