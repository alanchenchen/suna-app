/**
 * 界面装饰：用量指标、头部、命令面板、等待通知。
 */

import type { Dict } from "./types";

export const chrome: Dict = {
  // UsageRing（输入区工具行内嵌的上下文环）。
  "usage.contextAria": {
    zh: "上下文已用 {used} / {total} tokens",
    en: "Context {used} / {total} tokens",
  },
  "usage.context": { zh: "上下文", en: "Context" },
  "usage.input": { zh: "输入", en: "Input" },
  "usage.output": { zh: "输出", en: "Output" },
  "usage.cacheHit": { zh: "缓存命中", en: "Cache hit" },
  "usage.cacheRead": { zh: "缓存读取", en: "Cache read" },
  "usage.cacheWrite": { zh: "缓存写入", en: "Cache write" },
  "usage.inputDetail": {
    zh: "输入 tokens（含缓存读取 {cache}）",
    en: "Input tokens (incl. {cache} cached)",
  },
  "usage.speed": { zh: "速度", en: "Speed" },
  "usage.tpsHint": {
    zh: "模型输出速度（tokens/秒，最近一次请求）",
    en: "Output speed (tokens/sec, last request)",
  },
  // Header
  "header.overview": { zh: "任务总览", en: "Tasks" },
  "header.running": { zh: "运行中", en: "Running" },
  "header.waiting": { zh: "等待回答", en: "Waiting" },
  "header.idle": { zh: "空闲", en: "Idle" },
  "header.workspace": {
    zh: "你的本地 Runtime 工作空间",
    en: "Your local Runtime workspace",
  },
  "header.openSidebar": { zh: "打开会话列表", en: "Open session list" },
  "header.toggleTheme": { zh: "切换主题", en: "Toggle theme" },
  "header.lightMode": { zh: "切换为浅色主题", en: "Switch to light theme" },
  "header.darkMode": { zh: "切换为深色主题", en: "Switch to dark theme" },
  "header.openSettings": { zh: "Runtime 设置", en: "Runtime settings" },
  "header.clients": {
    zh: "{count} 个客户端",
    en: "{count} client(s)",
  },
  // 命令面板
  "cmd.searchPlaceholder": {
    zh: "搜索任务或输入命令…",
    en: "Search tasks or commands…",
  },
  "cmd.noResults": { zh: "没有匹配的结果", en: "No matching results" },
  "cmd.close": { zh: "关闭命令面板", en: "Close command palette" },
  "cmd.groupTasks": { zh: "任务", en: "Tasks" },
  "cmd.groupActions": { zh: "动作", en: "Actions" },
  "cmd.newTask": { zh: "新建任务…", en: "New task…" },
  "cmd.stopTask": { zh: "停止当前任务", en: "Stop current task" },
  "cmd.compact": { zh: "压缩上下文", en: "Compact context" },
  "cmd.settings": { zh: "打开设置", en: "Open settings" },
  "cmd.theme": { zh: "切换主题", en: "Toggle theme" },
  "cmd.localeZh": {
    zh: "切换语言（English）",
    en: "Switch language (English)",
  },
  "cmd.localeEn": { zh: "切换语言（中文）", en: "Switch language (中文)" },
  "cmd.current": { zh: "当前", en: "Current" },
  "cmd.untitled": { zh: "未命名任务", en: "Untitled task" },
  // 多任务通知条
  "waiting.notice": {
    zh: "{count} 个任务在等待你的回答",
    en: "{count} tasks waiting for you",
  },
  "waiting.go": { zh: "去看看", en: "Go" },
  "waiting.dismiss": { zh: "忽略等待通知", en: "Dismiss waiting notice" },
};
