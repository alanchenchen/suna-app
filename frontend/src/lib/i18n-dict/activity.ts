/**
 * 运行活动：状态条文案、工具与技能状态、子任务、轮次摘要。
 */

import type { Dict } from "./types";

export const activity: Dict = {
  // 活动卡（agent 状态）
  "activity.ask": { zh: "等待你的回答", en: "Waiting for you" },
  "activity.askDetail": {
    zh: "收到回复后会继续处理任务",
    en: "Will continue once you reply",
  },
  "activity.toolFailed": {
    zh: "工具执行未完成",
    en: "Tool execution incomplete",
  },
  "activity.guard": {
    zh: "等待你确认操作",
    en: "Waiting for your confirmation",
  },
  "activity.guardDetail": {
    zh: "此操作需要你确认后继续",
    en: "This action needs your confirmation to continue",
  },
  "activity.compact": { zh: "正在整理上下文", en: "Compacting context" },
  "activity.compactDetail": {
    zh: "整理完成后将继续任务",
    en: "Will continue once compacted",
  },
  "activity.skill": { zh: "正在准备技能", en: "Preparing skills" },
  "activity.skillDetail": {
    zh: "正在加载完成任务所需的能力",
    en: "Loading capabilities for this task",
  },
  "activity.toolRunning": { zh: "正在执行工具", en: "Running tool" },
  "activity.toolRunningDetail": {
    zh: "正在执行 {tool}",
    en: "Running {tool}",
  },
  "activity.replying": { zh: "正在回复", en: "Responding" },
  "activity.thinkingDetail": {
    zh: "Suna 正在梳理思路",
    en: "Suna is reasoning through the task",
  },
  "activity.replyingDetail": {
    zh: "Suna 正在生成回复",
    en: "Suna is writing the response",
  },
  "activity.toolDetail": {
    zh: "正在处理任务中的下一步",
    en: "Working on the next step",
  },
  "activity.model": { zh: "正在分析任务", en: "Analyzing task" },
  "activity.modelDetail": {
    zh: "Suna 正在组织下一步操作",
    en: "Suna is planning the next step",
  },
  "activity.pending": { zh: "等待模型响应", en: "Waiting for model" },
  "activity.pendingDetail": {
    zh: "Suna 正在等待模型返回结果",
    en: "Suna is waiting for the model to respond",
  },
  "activity.processing": { zh: "正在处理任务", en: "Processing task" },
  "activity.nextStep": {
    zh: "Suna 正在准备下一步",
    en: "Suna is preparing the next step",
  },
  // 工具行
  "tool.running": { zh: "执行中", en: "Running" },
  "tool.guard": { zh: "待确认", en: "Needs confirmation" },
  "tool.success": { zh: "完成", en: "Done" },
  "tool.failed": { zh: "失败", en: "Failed" },
  // exec 形态徽章：后台启动/查询 job/停止 job（前台 run 不标，保持安静）。
  "tool.execBackground": { zh: "后台", en: "Background" },
  "tool.execStatus": { zh: "查询", en: "Status" },
  "tool.execStop": { zh: "停止", en: "Stop" },
  "tool.execJobId": { zh: "Job ID", en: "Job ID" },
  "skill.loading": { zh: "加载中", en: "Loading" },
  "skill.reviewing": { zh: "校验中", en: "Reviewing" },
  "skill.loaded": { zh: "已加载", en: "Loaded" },
  "skill.done": { zh: "校验通过", en: "Verified" },
  "skill.error": { zh: "校验失败", en: "Verification failed" },
  "subtask.running": { zh: "运行中", en: "Running" },
  "subtask.success": { zh: "完成", en: "Done" },
  "subtask.failed": { zh: "失败", en: "Failed" },
  "toolSummary.title": { zh: "工具执行", en: "Tool activity" },
  "toolSummary.total": {
    zh: "共 {total} 次 · {success} 成功",
    en: "{total} runs · {success} succeeded",
  },
  "toolSummary.failed": { zh: "· {failed} 失败", en: "· {failed} failed" },
  // 状态条 / 运行详情
  "run.resume": { zh: "恢复执行", en: "Resume" },
  "run.failed": { zh: "运行失败", en: "Run failed" },
  "run.failedHint": {
    zh: "模型/服务中断，可恢复未完成的回合",
    en: "Model/service interrupted; the unfinished turn can be resumed",
  },
};
