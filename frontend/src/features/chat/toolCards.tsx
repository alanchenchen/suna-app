import { useState } from "react";
import { Icon } from "../../components/Icon";
import { useT } from "../../lib/i18n";
import type { SkillFlowItem, ToolFlowItem } from "../../lib/runtimeBridge";
import { execJobId, execMode, formatDuration, toolTarget } from "./toolSummary";

/** 兼容旧调用点：纯格式化 / 判定逻辑已抽到 toolSummary，此处 re-export。 */
export {
  execJobId,
  execMode,
  formatDuration,
  formatTurnDuration,
  toolTarget,
} from "./toolSummary";

/** 工具行：单行状态 + 工具名 + 目标摘要 + 耗时，点击展开参数与结果。
 * 紧凑形态是主流 agent UI 的共识（Claude Code / Cursor / OpenHands），
 * 一屏可扫读更多工具，展开才看细节。 */
export function ToolRow({ item }: { item: ToolFlowItem }) {
  const t = useT();
  const [expanded, setExpanded] = useState(false);
  const [resultCopied, setResultCopied] = useState(false);
  const status = item.status;
  const statusMeta = {
    running: {
      dot: "bg-blue animate-pulse",
      label: t("tool.running"),
      text: "text-blue-strong",
    },
    guard: {
      dot: "bg-amber animate-pulse",
      /* Runtime 语义：只有 decision=confirm 的 guard 才真的等用户；
         文案用“待确认”而非“等待授权”（smart 模式多数调用是自动审查）。 */
      label: t("tool.guard"),
      text: "text-amber",
    },
    success: {
      dot: "bg-green animate-[pop-in_260ms_cubic-bezier(0.2,0.8,0.2,1)_both]",
      label: t("tool.success"),
      text: "text-green",
    },
    failed: { dot: "bg-rose", label: t("tool.failed"), text: "text-rose" },
  }[status];
  const hasDetail =
    Boolean(item.params && Object.keys(item.params).length > 0) ||
    Boolean(item.result) ||
    Boolean(item.error);
  const iconTone = {
    running: "bg-blue-soft text-blue-strong",
    guard: "bg-amber-soft text-amber",
    success: "bg-green-soft text-green",
    failed: "bg-rose/15 text-rose",
  }[status];
  const target = toolTarget(item);
  const duration = formatDuration(item.durationMs);
  // exec 形态徽章：后台/查询/停止三种少数形态一眼区分；前台 run 不标。
  // 主题是单一靛蓝主色（不新造装饰色）：后台用中性色，status/stop
  // 复用语义色（blue=查询、rose=停止）。
  const mode = execMode(item);
  const modeBadge =
    mode === "background"
      ? {
          label: t("tool.execBackground"),
          cls: "bg-surface-subtle text-ink-soft",
        }
      : mode === "status"
        ? { label: t("tool.execStatus"), cls: "bg-blue-soft text-blue-strong" }
        : mode === "stop"
          ? { label: t("tool.execStop"), cls: "bg-rose/12 text-rose" }
          : undefined;
  const jobId = execJobId(item);
  return (
    <article className="animate-[message-in_320ms_cubic-bezier(0.2,0.8,0.2,1)_both] overflow-hidden rounded-[10px] border border-transparent transition-colors duration-150 hover:border-line hover:bg-surface-subtle/60">
      <button
        aria-expanded={expanded}
        className="flex w-full min-w-0 cursor-pointer items-center gap-2 px-2 py-[5px] text-left disabled:cursor-default"
        disabled={!hasDetail}
        onClick={() => setExpanded((value) => !value)}
        type="button"
      >
        <span
          aria-hidden="true"
          className={`h-[6px] w-[6px] shrink-0 rounded-full ${statusMeta.dot}`}
        />
        <span
          className={`grid h-[19px] w-[19px] shrink-0 place-items-center rounded-md ${iconTone}`}
        >
          <Icon name="tool" size={11} />
        </span>
        <code className="shrink-0 font-mono text-[11px] font-bold text-ink">
          {item.tool}
        </code>
        {modeBadge && (
          <span
            className={`shrink-0 rounded px-1 py-px text-[9px] font-extrabold ${modeBadge.cls}`}
          >
            {modeBadge.label}
          </span>
        )}
        {target && (
          <span className="min-w-0 flex-1 truncate font-mono text-[10.5px] text-ink-muted">
            {target}
          </span>
        )}
        {/* ml-auto：无 target 摘要时耗时/状态仍右对齐（有摘要时 flex-1 已撑满，
            ml-auto 无空闲空间可分配，两种行右侧元素位置一致）。 */}
        {duration && (
          <time className="ml-auto shrink-0 font-mono text-[10px] text-ink-muted">
            {duration}
          </time>
        )}
        <span
          className={`shrink-0 text-[10px] font-extrabold ${statusMeta.text}`}
        >
          {statusMeta.label}
        </span>
        {hasDetail && (
          <Icon
            name="chevron-down"
            size={12}
            className={`shrink-0 text-ink-muted transition-transform duration-200 ${expanded ? "rotate-180" : ""}`}
          />
        )}
      </button>
      {expanded && hasDetail && (
        <div className="mx-2 mb-2 space-y-2 rounded-lg border border-line/70 bg-surface-raised/60 px-2.5 py-2">
          {/* 后台 job 标识：可复制的 job_id，与 result 首行文案互为补充。 */}
          {jobId && (
            <div className="flex items-center gap-2">
              <span className="text-[10px] font-extrabold uppercase tracking-wide text-ink-muted">
                {t("tool.execJobId")}
              </span>
              <code className="min-w-0 flex-1 truncate rounded-md bg-surface-raised px-2 py-1 font-mono text-[10.5px] text-ink">
                {jobId}
              </code>
            </div>
          )}
          {item.params && Object.keys(item.params).length > 0 && (
            <div>
              <span className="mb-1 block text-[10px] font-extrabold uppercase tracking-wide text-ink-muted">
                {t("chat.params")}
              </span>
              <pre className="max-h-[180px] overflow-auto rounded-lg bg-surface-raised p-2.5 font-mono text-[10.5px] leading-relaxed text-ink-soft">
                {JSON.stringify(item.params, null, 2)}
              </pre>
            </div>
          )}
          {item.result && !item.error && (
            <div>
              <div className="mb-1 flex items-center justify-between">
                <span className="block text-[10px] font-extrabold uppercase tracking-wide text-ink-muted">
                  {t("chat.result")}
                </span>
                <button
                  aria-label={
                    resultCopied ? t("chat.resultCopied") : t("chat.copyResult")
                  }
                  className={`grid h-5 w-5 cursor-pointer place-items-center rounded-md transition-colors duration-150 hover:bg-surface-subtle ${
                    resultCopied
                      ? "text-green"
                      : "text-ink-muted hover:text-ink"
                  }`}
                  onClick={() => {
                    // 剪贴板写入失败静默忽略（非安全上下文等场景）。
                    void navigator.clipboard
                      ?.writeText(item.result ?? "")
                      .catch(() => undefined);
                    setResultCopied(true);
                    window.setTimeout(() => setResultCopied(false), 1600);
                  }}
                  type="button"
                >
                  <Icon name={resultCopied ? "check" : "copy"} size={11} />
                </button>
              </div>
              <pre className="max-h-[220px] overflow-auto whitespace-pre-wrap rounded-lg bg-surface-raised p-2.5 font-mono text-[10.5px] leading-relaxed text-ink-soft">
                {item.result}
                {item.resultTruncated && (
                  <span className="mt-1 block text-[10px] font-semibold text-ink-muted">
                    {t("chat.resultTruncated")}
                  </span>
                )}
              </pre>
            </div>
          )}
          {item.error && (
            <div>
              <span className="mb-1 block text-[10px] font-extrabold uppercase tracking-wide text-rose">
                {t("chat.error")}
              </span>
              <pre className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded-lg bg-surface-raised p-2.5 font-mono text-[10.5px] leading-relaxed text-rose">
                {item.result}
              </pre>
            </div>
          )}
        </div>
      )}
    </article>
  );
}

/** 技能行：单行状态 + 技能名 + 徽章，review 结论点击展开（SkillCard 行化）。 */
export function SkillRow({ item }: { item: SkillFlowItem }) {
  const t = useT();
  const [expanded, setExpanded] = useState(false);
  const statusMeta = {
    loading: {
      dot: "bg-blue animate-pulse",
      label: t("skill.loading"),
      text: "text-blue-strong",
    },
    reviewing: {
      dot: "bg-amber animate-pulse",
      label: t("skill.reviewing"),
      text: "text-amber",
    },
    loaded: { dot: "bg-green", label: t("skill.loaded"), text: "text-green" },
    done: { dot: "bg-green", label: t("skill.done"), text: "text-green" },
    error: { dot: "bg-rose", label: t("skill.error"), text: "text-rose" },
  }[item.status];
  const iconTone = {
    loading: "bg-blue-soft text-blue-strong",
    reviewing: "bg-amber-soft text-amber",
    loaded: "bg-green-soft text-green",
    done: "bg-green-soft text-green",
    error: "bg-rose/15 text-rose",
  }[item.status];
  return (
    <article className="animate-[message-in_320ms_cubic-bezier(0.2,0.8,0.2,1)_both] overflow-hidden rounded-[10px] border border-transparent transition-colors duration-150 hover:border-line hover:bg-surface-subtle/60">
      <button
        aria-expanded={expanded}
        className="flex w-full min-w-0 cursor-pointer items-center gap-2 px-2 py-[5px] text-left disabled:cursor-default"
        disabled={!item.detail}
        onClick={() => setExpanded((value) => !value)}
        type="button"
      >
        <span
          aria-hidden="true"
          className={`h-[6px] w-[6px] shrink-0 rounded-full ${statusMeta.dot}`}
        />
        <span
          className={`grid h-[19px] w-[19px] shrink-0 place-items-center rounded-md ${iconTone}`}
        >
          <Icon name="book" size={11} />
        </span>
        <span className="min-w-0 flex-1 truncate text-[11px] font-bold text-ink">
          {t("chat.skill", { name: item.name })}
        </span>
        <span
          className={`shrink-0 text-[10px] font-extrabold ${statusMeta.text}`}
        >
          {statusMeta.label}
        </span>
        {item.detail && (
          <Icon
            name="chevron-down"
            size={12}
            className={`shrink-0 text-ink-muted transition-transform duration-200 ${expanded ? "rotate-180" : ""}`}
          />
        )}
      </button>
      {expanded && item.detail && (
        <div className="mx-2 mb-2 rounded-lg border border-line/70 bg-surface-raised/60 px-2.5 py-2">
          <pre className="max-h-[180px] overflow-auto whitespace-pre-wrap rounded-lg bg-surface-raised p-2.5 font-mono text-[10.5px] leading-relaxed text-ink-soft">
            {item.detail}
          </pre>
        </div>
      )}
    </article>
  );
}

/** 兼容别名：旧调用点（测试/外部）仍可引用 ToolCard/SkillCard 名称。 */
export const ToolCard = ToolRow;
export const SkillCard = SkillRow;

/** 兼容旧调用点：子任务卡已拆到 SubtaskCard.tsx，此处 re-export。 */
export { SubtaskCard } from "./SubtaskCard";
