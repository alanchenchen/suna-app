/**
 * 设置面板：分类 Tab 与连接 Tab 的运行时状态 / 用量 / 主题 / 语言。
 */

import type { Dict } from "./types";

export const settings: Dict = {
  // 设置中心
  "settings.title": { zh: "Suna 设置", en: "Suna Settings" },
  "settings.tab.connection": { zh: "连接", en: "Connection" },
  "settings.tab.models": { zh: "模型", en: "Models" },
  "settings.tab.security": { zh: "安全", en: "Security" },
  "settings.tab.memory": { zh: "记忆", en: "Memory" },
  "settings.tab.skills": { zh: "技能", en: "Skills" },
  "settings.tab.mcp": { zh: "MCP", en: "MCP" },
  "settings.loading": { zh: "正在加载可用设置…", en: "Loading settings…" },
  // 设置各 Tab 高频
  "settings.save": { zh: "保存", en: "Save" },
  "settings.error": { zh: "错误", en: "Error" },
  "settings.close": { zh: "关闭设置", en: "Close settings" },
  "settings.tabs": { zh: "设置分类", en: "Settings sections" },
  // 连接 Tab
  "conn.status.ready": { zh: "已就绪", en: "Ready" },
  "conn.status.starting": { zh: "启动中", en: "Starting" },
  "conn.status.stopping": { zh: "停止中", en: "Stopping" },
  "conn.status.unavailable": { zh: "不可用", en: "Unavailable" },
  "conn.runtimeState": { zh: "运行状态", en: "Runtime state" },
  "conn.currentModel": { zh: "当前模型", en: "Current model" },
  "conn.connections": { zh: "连接数", en: "Connections" },
  "conn.uptime": { zh: "运行时长", en: "Uptime" },
  "conn.reconnect": { zh: "重新连接", en: "Reconnect" },
  "conn.usage": { zh: "用量", en: "Usage" },
  "conn.weekTokens": { zh: "本周 in/out", en: "Week in/out" },
  "conn.weekRequests": { zh: "本周请求", en: "Week requests" },
  "conn.monthTokens": { zh: "本月 in/out", en: "Month in/out" },
  "conn.monthRequests": { zh: "本月请求", en: "Month requests" },
  "conn.requests": { zh: "请求", en: "Requests" },
  "conn.inputTokens": { zh: "输入", en: "Input" },
  "conn.outputTokens": { zh: "输出", en: "Output" },
  "conn.versionAdvanced": {
    zh: "版本信息（高级）",
    en: "Version info (advanced)",
  },
  "conn.protocol": { zh: "协议", en: "Protocol" },
  "conn.context": { zh: "上下文", en: "Context" },
  "conn.theme": { zh: "主题", en: "Theme" },
  "conn.theme.system": { zh: "跟随系统", en: "System" },
  "conn.theme.light": { zh: "浅色", en: "Light" },
  "conn.theme.dark": { zh: "深色", en: "Dark" },
  "conn.language": { zh: "语言", en: "Language" },
  "conn.language.zh": { zh: "中文", en: "Chinese" },
};
