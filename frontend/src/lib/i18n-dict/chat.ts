/**
 * 对话：输入区、时间线、思考 / 工具 / 子任务、Guard 与 AskUser 决策卡。
 */

import type { Dict } from "./types";

export const chat: Dict = {
  // 工作台
  "chat.sendPlaceholder": { zh: "给 Suna 发送消息…", en: "Message Suna…" },
  "chat.modelPicker": { zh: "会话模型", en: "Session model" },
  "chat.restoring": { zh: "正在恢复会话…", en: "Restoring session…" },
  "chat.waitingInteraction": {
    zh: "等待你的处理",
    en: "Waiting for your input",
  },
  "chat.waitingInteractionHint": {
    zh: "正在获取详情…",
    en: "Fetching details…",
  },
  "chat.send": { zh: "发送消息", en: "Send message" },
  "chat.stopRun": { zh: "停止当前任务", en: "Stop current run" },
  "chat.timelineLabel": { zh: "会话消息", en: "Session messages" },
  "chat.processLabel": { zh: "执行过程", en: "Activity" },
  "chat.empty.title": { zh: "开始一个任务", en: "Start a task" },
  "chat.empty.desc": {
    zh: "告诉 Suna 你想在这个工作目录中完成什么，它会负责执行与推进。",
    en: "Tell Suna what to do in this workspace — it will execute and drive it forward.",
  },
  "chat.empty.hint": {
    zh: "打开命令面板，快速切换任务或执行操作",
    en: "Open the command palette to switch tasks or run actions",
  },
  "chat.empty.noModelTitle": {
    zh: "先配置模型，再开始任务",
    en: "Configure a model to get started",
  },
  "chat.empty.noModelDesc": {
    zh: "Suna 需要一个模型才能执行任务。配置 provider 和模型后即可开始。",
    en: "Suna needs a model to run tasks. Add a provider and model to begin.",
  },
  "chat.empty.noModelCta": {
    zh: "去配置模型",
    en: "Configure model",
  },
  "chat.noModelPlaceholder": {
    zh: "先配置模型后才能发送消息",
    en: "Configure a model before sending messages",
  },
  "chat.composerHint": {
    zh: "Enter 发送 · Shift+Enter 换行",
    en: "Enter to send · Shift+Enter for newline",
  },
  "chat.suggestion.analyze": {
    zh: "分析当前项目的代码结构，找出潜在问题并解释整体架构",
    en: "Analyze the codebase, surface issues and explain the architecture",
  },
  "chat.suggestion.analyzeLabel": {
    zh: "让 Suna 分析代码、查找问题并解释架构",
    en: "Have Suna analyze code, find issues and explain the architecture",
  },
  "chat.suggestion.fix": {
    zh: "修改项目中的问题文件、运行测试，并汇报最终结果",
    en: "Fix problem files, run tests and report the final result",
  },
  "chat.suggestion.fixLabel": {
    zh: "让它修改文件、运行测试并汇报结果",
    en: "Have it fix files, run tests and report",
  },
  "chat.copyMessage": { zh: "复制消息", en: "Copy message" },
  "chat.copyCode": { zh: "复制代码", en: "Copy code" },
  "chat.copied": { zh: "已复制", en: "Copied" },
  "chat.workedFor": { zh: "已工作", en: "Worked for" },
  "chat.copyResult": { zh: "复制工具结果", en: "Copy result" },
  "chat.resultCopied": { zh: "已复制工具结果", en: "Result copied" },
  "chat.moreHistory": {
    zh: "显示更早的 {count} 条消息",
    en: "Show {count} earlier messages",
  },
  "chat.backToLatest": { zh: "回到最新消息", en: "Back to latest" },
  "chat.result": { zh: "结果", en: "Result" },
  "chat.resultTruncated": { zh: "（结果已截断）", en: "(result truncated)" },
  "chat.params": { zh: "参数", en: "Params" },
  "chat.error": { zh: "错误", en: "Error" },
  "chat.thinking": { zh: "思考中", en: "Thinking" },
  "chat.viewThinking": { zh: "查看思考过程", en: "View thinking" },
  "chat.collapseThinking": { zh: "收起思考", en: "Collapse thinking" },
  "chat.skill": { zh: "技能 {name}", en: "Skill {name}" },
  "chat.subtask": { zh: "子任务", en: "Subtask" },
  "chat.subtaskTools": { zh: "{count} 个工具", en: "{count} tools" },
  "chat.subtaskWaiting": {
    zh: "等待子任务执行工具…",
    en: "Waiting for subtask tools…",
  },
  "chat.subtaskNoTools": {
    zh: "子任务未执行工具",
    en: "No tools ran in subtask",
  },
  "chat.expandFull": {
    zh: "展开完整内容（{kb}KB）",
    en: "Expand full content ({kb}KB)",
  },
  "chat.sendError": { zh: "消息发送失败。", en: "Failed to send message." },
  "chat.invalidImageUrl": {
    zh: "请输入以 http:// 或 https:// 开头的图片地址。",
    en: "Enter an image URL starting with http:// or https://",
  },
  "chat.imageUrl": { zh: "图片 URL", en: "Image URL" },
  "chat.addImage": { zh: "添加图片", en: "Add image" },
  "chat.removeImage": { zh: "移除图片 {url}", en: "Remove image {url}" },
  // 媒体引用摘要（kind=media）的友好展示。
  "chat.mediaImage": { zh: "图片", en: "Image" },
  "chat.waitingReply": { zh: "等待你的回答", en: "Waiting for you" },
  // 观察态占位符：状态条已说明“谁在跑/何时可接管”，这里只补一句
  // 为什么输入框不可用，避免同一句话出现两遍。
  "chat.viewOnlyPlaceholder": {
    zh: "任务结束后可在此输入…",
    en: "You can type here once the run finishes…",
  },
  "chat.inputLabel": { zh: "给 Suna 发送消息", en: "Message Suna" },
  "chat.steerPlaceholder": {
    zh: "引导运行中的任务…",
    en: "Steer the running task…",
  },
  "chat.removeSteering": {
    zh: "撤回此引导消息",
    en: "Remove steering message",
  },
  "chat.steeringLimit": {
    zh: "引导消息已达上限（{count} 条），可撤回后再发送。",
    en: "Steering limit reached ({count}). Remove one to send more.",
  },
  // 决策卡
  "guard.approve": { zh: "批准", en: "Approve" },
  "guard.reject": { zh: "拒绝", en: "Reject" },
  // guard 语义：decision=confirm 才真的等用户授权（smart 模式多数是
  // 自动审查，不该用“等待授权”吓用户）；confirm 卡才是真正的授权入口。
  "guard.title": { zh: "需要你的确认", en: "Your confirmation needed" },
  "ask.title": { zh: "Suna 有一个问题", en: "Suna has a question" },
  "ask.replyToContinue": { zh: "请回复后继续", en: "Reply to continue" },
  "ask.inputPlaceholder": { zh: "输入你的回答", en: "Type your answer" },
  "ask.answer": { zh: "回答", en: "Answer" },
  "ask.send": { zh: "发送", en: "Send" },
  "decision.otherClient": {
    zh: "此请求由其他客户端处理；当前窗口仅可查看。",
    en: "Handled by another client; this window is view-only.",
  },
};
