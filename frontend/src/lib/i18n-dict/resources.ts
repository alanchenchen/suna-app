/**
 * 设置面板资源 Tab：外部工具（MCP）、记忆、模型、安全、技能。
 */

import type { Dict } from "./types";

export const resources: Dict = {
  // MCP Tab
  "mcp.title": { zh: "外部工具", en: "External tools" },
  "mcp.loading": { zh: "加载中", en: "Loading" },
  "mcp.enabled": { zh: "已启用", en: "Enabled" },
  "mcp.failed": { zh: "失败", en: "Failed" },
  "mcp.disabled": { zh: "已禁用", en: "Disabled" },
  "mcp.toolCount": { zh: "{count} 个工具", en: "{count} tools" },
  "mcp.reload": { zh: "重载", en: "Reload" },
  "mcp.toggle": {
    zh: "启用外部工具 {name}",
    en: "Toggle external tool {name}",
  },
  // 记忆 Tab
  "memory.title": { zh: "记忆", en: "Memory" },
  "memory.clearAll": { zh: "清空全部", en: "Clear all" },
  "memory.delete": { zh: "删除", en: "Delete" },
  "memory.empty": { zh: "没有可用记忆。", en: "No memories yet." },
  "memory.clearConfirm": {
    zh: "清除所有记忆？此操作无法撤销。",
    en: "Clear all memories? This cannot be undone.",
  },
  "memory.deleteConfirm": { zh: "删除这条记忆？", en: "Delete this memory?" },
  "memory.item": {
    zh: "{kind} · 优先级 {priority}",
    en: "{kind} · priority {priority}",
  },
  // 模型 Tab
  "models.title": { zh: "模型列表", en: "Models" },
  "models.add": { zh: "添加模型", en: "Add model" },
  "models.protocol": { zh: "协议", en: "Protocol" },
  "models.modelName": { zh: "模型名", en: "Model name" },
  "models.endpointOptional": { zh: "（可选）", en: "(optional)" },
  "models.endpointKeep": {
    zh: "已设置，留空则不修改",
    en: "Set; leave empty to keep",
  },
  "models.strengths": {
    zh: "Strengths（逗号分隔，可选）",
    en: "Strengths (comma separated, optional)",
  },
  "models.subtaskFor": {
    zh: "Subtask For（逗号分隔，可选）",
    en: "Subtask For (comma separated, optional)",
  },
  "models.authMode": { zh: "认证方式", en: "Auth mode" },
  "models.authModeDefault": { zh: "默认", en: "Default" },
  "models.cancel": { zh: "取消", en: "Cancel" },
  "models.save": { zh: "保存", en: "Save" },
  "models.inUse": { zh: "使用中", en: "In use" },
  "models.setDefault": { zh: "设为默认", en: "Set default" },
  "models.edit": { zh: "编辑", en: "Edit" },
  "models.delete": { zh: "删除", en: "Delete" },
  "models.empty": {
    zh: "还没有模型。点击“添加模型”配置第一个。",
    en: 'No models yet. Click "Add model" to configure the first one.',
  },
  "models.error.required": {
    zh: "Provider 与模型名必填。",
    en: "Provider and model name are required.",
  },
  "models.error.endpoint": {
    zh: "Endpoint 必填。",
    en: "Endpoint is required.",
  },
  "models.error.save": { zh: "无法保存模型。", en: "Failed to save model." },
  "models.error.delete": {
    zh: "无法删除模型。",
    en: "Failed to delete model.",
  },
  "models.error.activate": {
    zh: "无法激活模型。",
    en: "Failed to activate model.",
  },
  "models.discover": {
    zh: "发现模型",
    en: "Discover models",
  },
  "models.discovering": {
    zh: "拉取中…",
    en: "Fetching…",
  },
  "models.discoverHint": {
    zh: "从 Provider 拉取模型列表…",
    en: "Fetching model list from provider…",
  },
  "models.error.discover": {
    zh: "无法拉取模型列表。",
    en: "Failed to fetch model list.",
  },
  "models.deleteConfirm": {
    zh: "删除模型 {name}？\n同时删除已保存的 API key。",
    en: "Delete model {name}?\nThis also deletes the saved API key.",
  },
  "models.deleteConfirmSimple": {
    zh: "删除模型 {name}？",
    en: "Delete model {name}?",
  },
  "models.deleteTitle": { zh: "删除模型", en: "Delete model" },
  // 安全 Tab
  "security.title": { zh: "操作确认", en: "Approval mode" },
  "security.desc": {
    zh: "Suna 在执行修改操作前如何征得你的同意。",
    en: "How Suna asks for your consent before making changes.",
  },
  "security.current": { zh: "当前", en: "Current" },
  "security.workspace": { zh: "工作目录", en: "Workspace" },
  "security.workspaceDesc": {
    zh: "Suna 只能在此目录内执行操作，目录之外的操作会被拒绝。",
    en: "Suna only operates inside this directory; actions outside are rejected.",
  },
  "security.workspaceEmpty": { zh: "（未设置）", en: "(not set)" },
  "security.mode.readonly": { zh: "只读（仅查看）", en: "Read-only" },
  "security.mode.readonlyDesc": {
    zh: "禁止一切修改操作",
    en: "No modifications allowed",
  },
  "security.mode.ask": { zh: "每次确认", en: "Ask every time" },
  "security.mode.askDesc": {
    zh: "每次修改前都询问你",
    en: "Ask before every change",
  },
  "security.mode.auto": { zh: "自动放行", en: "Auto allow" },
  "security.mode.autoDesc": {
    zh: "不询问，直接执行",
    en: "Run without asking",
  },
  "security.mode.smart": { zh: "智能确认", en: "Smart approval" },
  "security.mode.smartDesc": {
    zh: "低风险自动执行，高风险询问（推荐）",
    en: "Auto-run low risk, ask for high risk (recommended)",
  },
  "security.error.save": {
    zh: "无法保存确认模式。",
    en: "Failed to save approval mode.",
  },
  // 技能 Tab
  "skills.title": { zh: "技能", en: "Skills" },
  "skills.project": { zh: "项目", en: "Project" },
  "skills.toggle": { zh: "启用技能 {name}", en: "Toggle skill {name}" },
};
