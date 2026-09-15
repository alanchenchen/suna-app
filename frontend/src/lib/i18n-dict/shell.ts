/**
 * 应用壳与会话列表：导航、总览、侧栏、会话状态、相对时间。
 */

import type { Dict } from "./types";

export const shell: Dict = {
  // 应用壳
  "nav.overview": { zh: "总览", en: "Overview" },
  "nav.task": { zh: "任务", en: "Task" },
  "nav.settings": { zh: "设置", en: "Settings" },
  "overview.subtitle.connected": {
    zh: "Suna Runtime 已连接，随时可接管任务",
    en: "Runtime connected — take over any task",
  },
  "overview.subtitle.disconnected": {
    zh: "Suna Runtime 未连接",
    en: "Runtime disconnected",
  },
  "overview.new": { zh: "新建任务", en: "New task" },
  "overview.needsYou": { zh: "需要你处理", en: "Needs you" },
  "overview.running": { zh: "运行中", en: "Running" },
  "overview.recent": { zh: "最近任务", en: "Recent" },
  "overview.empty.needsYou": {
    zh: "没有待处理的事项",
    en: "Nothing needs you",
  },
  "overview.empty": { zh: "暂无", en: "None" },
  "overview.onboarding.title": {
    zh: "配置一个模型开始使用",
    en: "Configure a model to get started",
  },
  "overview.onboarding.desc": {
    zh: "Suna 还没有可用的模型。添加模型（如 DeepSeek）后即可新建任务。",
    en: "No model configured yet. Add one (e.g. DeepSeek) to start new tasks.",
  },
  "overview.onboarding.cta": { zh: "去配置模型", en: "Configure model" },
  "overview.reconnect": { zh: "重新连接 Runtime", en: "Reconnect Runtime" },
  // 侧栏
  "sidebar.search": { zh: "搜索任务…", en: "Search tasks…" },
  "sidebar.empty": {
    zh: "还没有任务。创建一个任务开始吧。",
    en: "No tasks yet. Create one to start.",
  },
  "sidebar.noMatch": { zh: "没有匹配的任务。", en: "No matching tasks." },
  "sidebar.connected": { zh: "Runtime 已连接", en: "Runtime connected" },
  "sidebar.disconnected": {
    zh: "Runtime 未连接，点击重连",
    en: "Runtime disconnected — click to reconnect",
  },
  "sidebar.newTask": { zh: "新建任务", en: "New task" },
  "sidebar.closeList": { zh: "关闭会话列表", en: "Close session list" },
  "sidebar.sessionLabel": { zh: "会话", en: "Sessions" },
  "sidebar.recent": { zh: "最近会话", en: "Recent sessions" },
  "sidebar.groupPending": { zh: "有待处理任务", en: "Has pending tasks" },
  "sidebar.activeTasks": { zh: "进行中", en: "Active" },
  "sidebar.pin": { zh: "置顶会话", en: "Pin session" },
  "sidebar.unpin": { zh: "取消置顶", en: "Unpin session" },
  "sidebar.rename": { zh: "重命名会话", en: "Rename session" },
  "sidebar.leave": { zh: "退出会话", en: "Leave session" },
  "sidebar.delete": { zh: "删除会话", en: "Delete session" },
  "sidebar.sessionActions": { zh: "会话操作", en: "Session actions" },
  "sidebar.openCommands": {
    zh: "打开命令面板（⌘K）",
    en: "Open command palette (⌘K)",
  },
  "sidebar.untitled": { zh: "未命名会话", en: "Untitled session" },
  "sidebar.opening": { zh: "正在打开…", en: "Opening…" },
  "sidebar.join": { zh: "加入", en: "Join" },
  "sidebar.joinRunning": {
    zh: "加入正在运行的会话",
    en: "Join running session",
  },
  "session.status.idle": { zh: "空闲", en: "Idle" },
  "session.status.running": { zh: "正在运行", en: "Running" },
  "session.status.waiting": { zh: "等待你的回答", en: "Waiting for you" },
  "session.status.compacting": { zh: "正在压缩上下文", en: "Compacting" },
  "time.justNow": { zh: "刚刚", en: "just now" },
  "time.minutesAgo": { zh: "{m} 分钟前", en: "{m} minutes ago" },
  "time.hoursAgo": { zh: "{h} 小时前", en: "{h} hours ago" },
};
