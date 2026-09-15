/**
 * 连接与安装：Runtime 连接面板、安装步骤、连接失败诊断。
 */

import type { Dict } from "./types";

export const connect: Dict = {
  // 连接页
  "connect.title": { zh: "连接 Runtime", en: "Connect Runtime" },
  "connect.connecting": {
    zh: "正在连接你的工作空间",
    en: "Connecting to your workspace",
  },
  "connect.desc": {
    zh: "通过本地 Gateway 连接 Suna Runtime。",
    en: "Connect to Suna Runtime via the local gateway.",
  },
  "connect.button": { zh: "连接 Runtime", en: "Connect" },
  "connect.connectingBtn": { zh: "正在连接…", en: "Connecting…" },
  // Runtime 引导安装
  "install.title": { zh: "安装 Suna Runtime", en: "Install Suna Runtime" },
  "install.start": { zh: "开始安装", en: "Install" },
  "install.retry": { zh: "重试安装", en: "Retry" },
  "install.cancel": { zh: "取消", en: "Cancel" },
  "install.downloading": { zh: "正在下载", en: "Downloading" },
  "install.downloadingUnknown": { zh: "正在下载…", en: "Downloading…" },
  "install.errorUnknown": {
    zh: "安装失败，未知错误。",
    en: "Installation failed with an unknown error.",
  },
  "install.errorHint": {
    zh: "可前往 GitHub Releases 手动下载，或检查网络后重试。",
    en: "You can download manually from GitHub Releases, or check your network and retry.",
  },
  "install.step.detect": { zh: "检测 Runtime", en: "Detecting runtime" },
  "install.step.download": { zh: "下载中", en: "Downloading" },
  "install.step.verify": { zh: "校验中", en: "Verifying" },
  "install.step.install": { zh: "安装中", en: "Installing" },
  "install.step.start": { zh: "启动中", en: "Starting" },
  // 连接失败面板
  "status.noRuntime.title": {
    zh: "未检测到 Suna Runtime",
    en: "Suna Runtime not detected",
  },
  "status.noRuntime.desc": {
    zh: "请确认已在本机安装并启动 Suna Runtime，然后重试连接。",
    en: "Install and start Suna Runtime on this machine, then retry.",
  },
  "status.noRuntime.hint": {
    zh: "在终端运行 suna serve --json 后，保持本地 Gateway 运行。",
    en: "Run suna serve --json in a terminal and keep the local Gateway running.",
  },
  "status.incompatible.title": {
    zh: "Runtime 响应不兼容",
    en: "Incompatible Runtime response",
  },
  "status.incompatible.desc": {
    zh: "本机 Runtime 返回了当前 Gateway 无法识别的响应。",
    en: "The Runtime returned a response this Gateway cannot understand.",
  },
  "status.incompatible.hint": {
    zh: "请检查 Suna App 和 Suna Runtime 是否使用兼容版本，然后重试。",
    en: "Check that Suna App and Runtime versions are compatible, then retry.",
  },
  "status.version.title": {
    zh: "Runtime 版本不兼容",
    en: "Incompatible Runtime version",
  },
  "status.version.desc": {
    zh: "已检测到 Suna Runtime，但它不支持所需的公开协议。",
    en: "Suna Runtime is present but does not support the required protocol.",
  },
  "status.version.hint": {
    zh: "请更新 Suna Runtime 后重试。",
    en: "Update Suna Runtime and retry.",
  },
  "status.code": { zh: "状态代码", en: "Status code" },
  "status.retry": { zh: "重新检测", en: "Retry" },
  "status.next": { zh: "下一步", en: "Next step" },
  "status.connecting": {
    zh: "正在连接你的工作空间",
    en: "Connecting to your workspace",
  },
  "status.detecting": {
    zh: "正在检测本机 Suna Runtime…",
    en: "Detecting local Suna Runtime…",
  },
  "status.needsAttention": {
    zh: "连接需要你的注意",
    en: "Connection needs your attention",
  },
};
