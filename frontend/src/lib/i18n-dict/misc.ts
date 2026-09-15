/**
 * 其他：新建任务对话框、状态条、通用按钮、操作反馈 toast。
 */

import type { Dict } from "./types";

export const misc: Dict = {
  // 新建任务对话框
  "create.create": { zh: "创建", en: "Create" },
  "create.cancel": { zh: "取消", en: "Cancel" },
  // 新建任务对话框
  "create.renameTitle": { zh: "重命名会话", en: "Rename session" },
  "create.renameDesc": {
    zh: "留空可恢复为未命名会话。",
    en: "Leave empty to revert to untitled.",
  },
  "create.sessionTitle": { zh: "会话标题", en: "Session title" },
  "create.createTask": { zh: "新建任务", en: "New task" },
  "create.desc": {
    zh: "选择项目目录，Suna 将在此目录内执行任务。",
    en: "Choose a project directory; Suna will work inside it.",
  },
  "create.error.required": {
    zh: "请选择或输入一个项目目录。",
    en: "Choose or enter a project directory.",
  },
  "create.error.failed": {
    zh: "无法创建会话。",
    en: "Failed to create session.",
  },
  "create.project": { zh: "项目", en: "Project" },
  "create.searchPlaceholder": {
    zh: "搜索或输入路径…",
    en: "Search or enter a path…",
  },
  "create.manualPath": { zh: "手动输入新路径…", en: "Enter a new path…" },
  "create.newPath": { zh: "新路径", en: "New path" },
  "create.titleOptional": { zh: "标题（可选）", en: "Title (optional)" },
  "create.titlePlaceholder": { zh: "新任务", en: "New task" },
  "create.creating": { zh: "正在创建…", en: "Creating…" },
  // 状态条
  "statusbar.observing": {
    zh: "正在观察运行中的会话",
    en: "Observing a running session",
  },
  "statusbar.otherClient": {
    zh: "会话正在其他客户端运行",
    en: "Session running in another client",
  },
  "statusbar.canTakeOver": {
    zh: "任务结束后可接管输入",
    en: "You can take over when it finishes",
  },
  "statusbar.viewOnly": {
    zh: "当前窗口仅可查看，任务由另一个客户端控制",
    en: "View-only; another client controls the task",
  },
  "statusbar.close": { zh: "关闭", en: "Close" },
  // 通用
  "common.close": { zh: "关闭", en: "Close" },
  "common.closeNotice": { zh: "关闭通知", en: "Dismiss notification" },
  "common.closeSidebar": { zh: "关闭会话列表", en: "Close session list" },
  "common.cancel": { zh: "取消", en: "Cancel" },
  "common.closeSettings": { zh: "关闭设置", en: "Close settings" },
  "common.mainNav": { zh: "主导航", en: "Main navigation" },
  // 操作反馈（sessionActions / runtimeEvents）
  "action.sessionCreated": { zh: "会话已创建", en: "Session created" },
  "action.createFailed": {
    zh: "无法创建会话。",
    en: "Failed to create session.",
  },
  "action.imagePlaceholder": { zh: "[图片]", en: "[image]" },
  "action.sessionSwitched": { zh: "会话已切换。", en: "Session switched." },
  "action.modelSwitched": {
    zh: "已切换模型：{model}",
    en: "Switched to model: {model}",
  },
  "action.titleUpdated": { zh: "会话标题已更新", en: "Session title updated" },
  "action.titleUpdateFailed": {
    zh: "无法更新会话标题。",
    en: "Failed to update session title.",
  },
  "action.detached": { zh: "已退出当前会话", en: "Left the current session" },
  "action.detachFailed": {
    zh: "无法退出会话。",
    en: "Failed to leave session.",
  },
  "action.deleteConfirm": {
    zh: "删除此会话？",
    en: "Delete this session?",
  },
  "action.deleteConfirmButton": { zh: "删除", en: "Delete" },
  "action.deleteDescription": {
    zh: "此操作无法撤销，会话的历史记录将被永久删除。",
    en: "This cannot be undone. The session history will be permanently deleted.",
  },
  "action.deleted": { zh: "会话已删除", en: "Session deleted" },
  "action.deleteFailed": {
    zh: "无法删除会话。",
    en: "Failed to delete session.",
  },
  "action.attachFailed": {
    zh: "无法附加会话。",
    en: "Failed to attach session.",
  },
  "action.connectFailed": {
    zh: "无法连接 Runtime。",
    en: "Failed to connect to Runtime.",
  },
};
