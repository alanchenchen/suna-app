// 静态官网脚本：无构建步骤、无依赖，负责语言、主题、截图与滚动动画。
(() => {
  const messages = {
    en: {
      navUninstall: "Uninstall",
      uninstallTitle: "Uninstalling",
      uninstallLede: "Nothing is left behind and nothing shared is taken. You pick what goes.",
      uninstallMacTitle: "macOS",
      uninstallMac1: "Use the menu bar: Suna → Uninstall Suna…",
      uninstallMac2: "Confirm. The App moves itself to the Trash.",
      uninstallMacNote: "Dragging the App to the Trash only removes the App itself — the Runtime and its data stay.",
      uninstallWinTitle: "Windows",
      uninstallWin1: "Open Settings → Apps → Installed apps.",
      uninstallWin2: "Find Suna and choose Uninstall. Uninstall.exe in the install folder works too.",
      uninstallWinNote: "A silent uninstall never deletes shared data.",
      uninstallRemovesTitle: "What gets removed",
      uninstallRemovesBody: "The App, its shortcuts and uninstall entry, its own preferences and logs, and a Runtime only when the App installed it and nothing is using it. A Runtime you installed yourself is never touched.",
      uninstallKeepsTitle: "What stays",
      uninstallKeepsBody: "~/.suna — sessions, configuration, credentials and attachments, shared with the terminal client — stays by default. Tick “also delete shared data” and confirm once more to remove it.",
      navFeatures: "Features",
      navTour: "Tour",
      navDownload: "Download",
      navFaq: "FAQ",
      eyebrow: "Desktop client for Suna",
      heroTitle: "Your agent, in a window.",
      heroLede: "Suna App connects to the Suna Runtime on your machine and puts the conversation, the tool calls and the approvals in one native window.",
      ctaDownload: "Download",
      ctaSource: "View source",
      heroFine: "macOS 13+ and Windows 10+ · Go + MyGo · needs an installed Suna Runtime",
      featuresTitle: "What it does",
      featuresLede: "The parts you touch every day.",
      f1Title: "Open and chat",
      f1Body: "No empty chat list, no setup wizard. The first message starts the session, and the sidebar only shows up when you actually have more than one.",
      f2Title: "Tool calls stay short",
      f2Body: "One line per call, and repeated calls of the same kind stack together. Expand reasoning and subtasks when you want the details.",
      f3Title: "Approvals wait for you",
      f3Body: "When the agent needs permission or an answer, the card shows up in the conversation with the command and the reason. Nothing is auto-approved.",
      f4Title: "Shares data with the terminal",
      f4Body: "One ~/.suna, two clients. Start something in the terminal, pick it up in the App — closing the window never kills a running task.",
      tourTitle: "A quick look",
      tourLede: "Screenshots rendered by the app itself.",
      t1Title: "Start here",
      t1Body: "Type, paste an image, or drop a file. Nothing is created until you send.",
      t2Title: "Approve in place",
      t2Body: "When something needs your call, the command and the reason show up in the conversation.",
      bandTitle: "A native app, not a web page.",
      bandBody: "Pure Go with MyGo's GPU renderer, the system text engine and system fonts. No bundled browser, no bundled fonts, and no second agent runtime.",
      downloadTitle: "Get Suna App",
      downloadLede: "We picked the build for this machine. Change the architecture if we guessed wrong — the App finds an existing Runtime, or offers to install one.",
      recommended: "For this device",
      macBody: "A disk image with Suna.app inside. Drag it to Applications and you're done. Needs macOS 13 Ventura or later.",
      winBody: "An installer that puts Suna.exe in place and adds an entry to Installed apps. Needs Windows 10 or 11.",
      downloadDmg: "Download .dmg",
      downloadSetup: "Download installer",
      signNote: "Heads up: macOS builds are ad-hoc signed without Developer ID or notarization, and Windows builds have no Authenticode signature. Your system may ask you to confirm the first launch. Automatic updates are verified by the App itself.",
      blockedTitle: "If your system blocks the first launch",
      blockedLede: "Suna App is not signed with a commercial certificate yet, so macOS and Windows may warn you the first time. It is the same warning any unsigned app gets. Nothing is installed behind your back: the App only talks to the Runtime you already have, and keeps its data in ~/.suna.",
      blockedMacTitle: "macOS",
      blockedMac1: "Double-click Suna. If it says the developer cannot be verified, click Done.",
      blockedMac2: "Open System Settings → Privacy & Security.",
      blockedMac3: "Scroll to the bottom and click Open Anyway.",
      blockedMac4: "Double-click Suna again and confirm Open.",
      blockedMacNote: "Right-click → Open no longer works on macOS 15 and later. The Privacy & Security route is the only one.",
      blockedWinTitle: "Windows",
      blockedWin1: "Run the installer. SmartScreen may say Windows protected your PC.",
      blockedWin2: "Click More info.",
      blockedWin3: "Click Run anyway.",
      blockedWinNote: "Windows shows this for any installer without an Authenticode signature. The entry disappears once enough people install it.",
      dataTitle: "Where your stuff lives",
      d1Title: "One ~/.suna, two clients",
      d1Body: "Sessions, configuration, credentials and attachments all sit in ~/.suna, shared with the terminal client. An App-managed Runtime lives there too. The App never keeps a second copy.",
      d2Title: "Uninstalling asks first",
      d2Body: "It removes the App, its known preferences and logs, and a Runtime only when the App installed it and nothing is using it. ~/.suna stays unless you tick the box and confirm again.",
      faqTitle: "Things people ask",
      q1: "Do I need to install Suna Runtime separately?",
      a1: "Yes — the App is only a client and ships without a Runtime. If you already use the terminal version you have one; if not, the App offers to install the paired release. A Runtime you installed yourself is never replaced.",
      q2: "Can I use it together with the terminal client?",
      a2: "Yes — both read the same ~/.suna. Closing the App doesn't cancel a task running in the terminal, and the terminal keeps working while the App is open.",
      q3: "Will an App update change my Runtime?",
      a3: "Only the relaunch after an App update tries to bring an older App-managed Runtime up to the paired version, and it keeps the old one when the Runtime is busy or can't be updated safely. Ordinary launches never check for Runtime updates.",
      q4: "What's the little robot?",
      q5: "macOS or Windows says the app is unsafe. Is it?",
      a5: "No — it is the warning any app without a commercial code-signing certificate gets. The steps above show how to allow the first launch. Suna App does not bundle a browser or a second agent, and keeps every file it creates in ~/.suna.",
      a4: "A status indicator. It blinks when idle, narrows its eyes while thinking, breathes while a task runs, and smiles when a turn finishes. With Reduce Motion on, or in the background, it holds still.",
      footerNote: "Suna App is an independent desktop client. The agent, its tools and its memory all stay in the Runtime.",
      footerChangelog: "Changelog",
      title: "Suna App — the desktop client for Suna",
      switchLanguage: "切换语言",
      switchTheme: "Switch theme",
      shotEmpty: "Suna App empty state",
      shotGuard: "Suna App approval card",
      demoAria: "Suna App demo: a question, an answer with two tool calls, and an approval card",
      demoUser: "The build keeps failing after I pulled. Can you look?",
      demoAssistant: "The stage step runs before the build, so the locale code is never generated. I moved it after the build and go build ./... passes now.",
      demoTool1: "Read file",
      demoTool2: "2 steps · Commands",
      demoDone: "Done",
      demoApprovalTitle: "Approval needed",
      demoApprovalReason: "Publishing packages is blocked by policy",
      demoReject: "Reject",
      demoAllow: "Allow",
      demoPlaceholder: "Message Suna…",
      demoAddModel: "Add model",
    },
    "zh-Hans": {
      navUninstall: "卸载",
      uninstallTitle: "卸载",
      uninstallLede: "不会留垃圾，也不会顺手删掉共享的东西。删什么由你决定。",
      uninstallMacTitle: "macOS",
      uninstallMac1: "菜单栏：Suna →「卸载 Suna…」。",
      uninstallMac2: "确认后 App 会把自己移到废纸篓。",
      uninstallMacNote: "直接拖进废纸篓只会删掉 App 本体，运行组件和数据都还在。",
      uninstallWinTitle: "Windows",
      uninstallWin1: "打开「设置 → 应用 → 已安装的应用」。",
      uninstallWin2: "找到 Suna 点卸载；安装目录里的 Uninstall.exe 也一样。",
      uninstallWinNote: "静默卸载永远不会删除共享数据。",
      uninstallRemovesTitle: "会删掉什么",
      uninstallRemovesBody: "App 本体、快捷方式和卸载项、它自己的偏好和日志；运行组件只在能确认是 App 装的、而且当前没在用的时候才删。你自己装的运行组件一律不动。",
      uninstallKeepsTitle: "会保留什么",
      uninstallKeepsBody: "~/.suna 默认保留——里面的会话、配置、凭据和附件和终端版共用。只有勾上「同时删除共享数据」、再确认一次才会删。",
      navFeatures: "功能",
      navTour: "看看界面",
      navDownload: "下载",
      navFaq: "常见问题",
      eyebrow: "Suna 的桌面客户端",
      heroTitle: "让你的 Agent 有个窗口。",
      heroLede: "Suna App 连上你机器上的 Suna Runtime，把对话、工具调用和审批放在一个原生窗口里。",
      ctaDownload: "下载",
      ctaSource: "看看源码",
      heroFine: "macOS 13+ 和 Windows 10+ · Go + MyGo · 需要已安装的 Suna Runtime",
      featuresTitle: "它能做什么",
      featuresLede: "日常会用到的部分。",
      f1Title: "打开就能聊",
      f1Body: "没有空会话列表，也没有配置向导。第一条消息才开会话，侧栏只在你真的有好几段对话时才出现。",
      f2Title: "工具调用不刷屏",
      f2Body: "一次调用一行，连续的同类操作会合在一起。想看思考过程和子任务再展开。",
      f3Title: "审批等你点",
      f3Body: "需要授权或回答时，卡片带着命令和原因出现在对话里，不会自动通过。",
      f4Title: "和终端版共用数据",
      f4Body: "一个 ~/.suna，两个客户端。终端里开的事，App 里接着看——关窗口不会杀掉正在跑的任务。",
      tourTitle: "先看一眼",
      tourLede: "截图来自 App 本身。",
      t1Title: "从这里开始",
      t1Body: "打字、粘图，或者拖文件进来。发送之前不会创建任何东西。",
      t2Title: "就地审批",
      t2Body: "需要你拍板时，要执行的命令和原因会直接出现在对话里。",
      bandTitle: "原生应用，不是网页套壳。",
      bandBody: "纯 Go 加 MyGo 的 GPU 渲染，文本交给系统引擎和系统字体。不打包浏览器，不打包字体，也不起第二个 Agent runtime。",
      downloadTitle: "下载 Suna App",
      downloadLede: "已经帮你选好这台机器的版本。猜错了就换个架构——App 会复用已有的 Runtime，没有才引导安装。",
      recommended: "适合本机",
      macBody: "磁盘映像，里面就是 Suna.app。拖进「应用程序」就完事。需要 macOS 13 Ventura 或更新。",
      winBody: "安装程序，会放好 Suna.exe，并加进「已安装的应用」。需要 Windows 10 或 11。",
      downloadDmg: "下载 .dmg",
      downloadSetup: "下载安装程序",
      signNote: "提醒一下：macOS 是 ad hoc 签名，没有 Developer ID 和公证；Windows 没有 Authenticode。首次打开系统可能要你确认。自动更新由 App 自己验签。",
      blockedTitle: "首次打开被系统拦了？",
      blockedLede: "Suna App 还没有买商业代码签名证书，所以 macOS 和 Windows 第一次运行都会警告。任何没签名的应用都会遇到这个提示。它不会偷偷装东西：只连你已有的 Runtime，数据放在 ~/.suna。",
      blockedMacTitle: "macOS",
      blockedMac1: "双击 Suna。如果提示「无法验证开发者」，点「完成」。",
      blockedMac2: "打开 系统设置 → 隐私与安全性。",
      blockedMac3: "滚到底部，点「仍要打开」。",
      blockedMac4: "再双击一次 Suna，确认「打开」。",
      blockedMacNote: "macOS 15 起右键 → 打开已经失效，只能走隐私与安全性。",
      blockedWinTitle: "Windows",
      blockedWin1: "运行安装程序。SmartScreen 可能提示「Windows 已保护你的电脑」。",
      blockedWin2: "点「更多信息」。",
      blockedWin3: "点「仍要运行」。",
      blockedWinNote: "任何没有 Authenticode 签名的安装包都会这样。装的人多了，这个提示会消失。",
      dataTitle: "你的东西放在哪",
      d1Title: "一个 ~/.suna，两个客户端",
      d1Body: "会话、配置、凭据和附件都在 ~/.suna，和终端版共用；App 托管的 Runtime 也在那儿。App 不另存第二份。",
      d2Title: "卸载前会先问你",
      d2Body: "会移除 App、已知的偏好和日志；只有确认是 App 装的、而且没人用着，才动 Runtime。~/.suna 默认留着，除非你勾选并再确认一次。",
      faqTitle: "大家常问的",
      q1: "需要另外装 Suna Runtime 吗？",
      a1: "需要，App 只是个客户端，安装包里没有 Runtime。如果你已经在用终端版，那就已经有了；如果本机没有，App 会引导安装配套版本。你自己装的那个不会被替换。",
      q2: "能和终端版一起用吗？",
      a2: "能，两边读的是同一份 ~/.suna。关掉 App 不会取消终端里正在跑的任务，终端也能在 App 开着的时候继续用。",
      q3: "更新 App 会动我的 Runtime 吗？",
      a3: "只有 App 更新后那次重启，会试着把旧的托管 Runtime 升到配套版本；它正忙或者没法安全更新，就留着旧版。平时启动不查组件更新。",
      q4: "那个小机器人是啥？",
      q5: "macOS 或 Windows 说这应用不安全，是真的吗？",
      a5: "不是。任何没买商业代码签名证书的应用都会收到这个提示。上面写了怎么放行第一次启动。Suna App 不打包浏览器，也不起第二个 Agent，它创建的文件都在 ~/.suna。",
      a4: "状态指示器。空闲会眨眼，思考时眯起眼睛，运行中眼睛轻轻呼吸，完成时眯成笑眼。开了「减少动态效果」或在后台，它就不动。",
      footerNote: "Suna App 是独立的桌面客户端，Agent、工具和记忆都留在 Runtime 里。",
      footerChangelog: "更新日志",
      title: "Suna App — Suna 的桌面客户端",
      switchLanguage: "Switch language",
      switchTheme: "切换主题",
      shotEmpty: "Suna App 空状态",
      shotGuard: "Suna App 审批卡片",
      demoAria: "Suna App 演示：一句提问、带两次工具调用的回答，以及一张审批卡片",
      demoUser: "拉完代码构建就一直失败，帮我看下？",
      demoAssistant: "stage 步骤跑在 build 前面，本地化代码根本没生成。我把它挪到 build 之后，现在 go build ./... 能过了。",
      demoTool1: "读取文件",
      demoTool2: "2 个步骤 · 命令",
      demoDone: "完成",
      demoApprovalTitle: "需要审批",
      demoApprovalReason: "策略禁止发布 npm 包",
      demoReject: "拒绝",
      demoAllow: "允许",
      demoPlaceholder: "给 Suna 发消息…",
      demoAddModel: "添加模型",
    },
  };

  const releasesPage = "https://github.com/alanchenchen/suna-app/releases";
  // 直链不需要 GitHub API：releases/download/<tag>/<文件名> 就是产物地址。
  // 未认证的 API 每小时只有 60 次，访客一多就限流，下载按钮会退回 Releases 页。
  const downloadBase = "https://github.com/alanchenchen/suna-app/releases/download/";
  // 版本号从仓库里的 suna-app-info.json 读：raw.githubusercontent.com 带 CORS 头，
  // releases/download 没有，所以不能直接 fetch 产物路径。
  const infoURL = "https://raw.githubusercontent.com/alanchenchen/suna-app/main/suna-app-info.json";
  // fallbackVersion 是页面发布时已知的版本；拿不到时用它。
  const fallbackVersion = "v0.1.0";

  const root = document.documentElement;
  const langButton = document.getElementById("lang");
  const themeButton = document.getElementById("theme");
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)");
  const reducedMotion = window.matchMedia("(prefers-reduced-motion: reduce)");

  const storage = {
    get(key) {
      try {
        return localStorage.getItem(key);
      } catch {
        return null;
      }
    },
    set(key, value) {
      try {
        localStorage.setItem(key, value);
      } catch {
        // 隐私模式禁用存储时只影响本次会话。
      }
    },
  };

  let locale = storage.get("suna-locale");
  if (locale !== "en" && locale !== "zh-Hans") {
    const preferred = (navigator.languages || [navigator.language || "en"]).join(",");
    locale = /(^|,)zh\b/i.test(preferred) ? "zh-Hans" : "en";
  }

  function isDark() {
    const saved = storage.get("suna-theme");
    if (saved === "light") return false;
    if (saved === "dark") return true;
    return prefersDark.matches;
  }

  // 截图随主题切换：同一份界面在深浅色下都用真实渲染结果。
  function applyShots() {
    const theme = isDark() ? "dark" : "light";
    const lang = locale === "en" ? "en" : "zh";
    for (const img of document.querySelectorAll(".shot")) {
      const name = img.dataset.shotName;
      img.src = `assets/app-${name}-${theme}-${lang}.png`;
      img.alt = messages[locale][name === "empty" ? "shotEmpty" : "shotGuard"];
    }
  }

  function applyLocale() {
    const table = messages[locale];
    root.lang = locale;
    document.title = table.title;
    for (const node of document.querySelectorAll("[data-i18n]")) {
      const value = table[node.dataset.i18n];
      if (value) node.textContent = value;
    }
    for (const node of document.querySelectorAll("[data-i18n-aria]")) {
      const value = table[node.dataset.i18nAria];
      if (value) node.setAttribute("aria-label", value);
    }
    langButton.textContent = locale === "en" ? "EN" : "中文";
    langButton.setAttribute("aria-label", table.switchLanguage);
    themeButton.setAttribute("aria-label", table.switchTheme);
    downloadState.render();
    applyShots();
    storage.set("suna-locale", locale);
    // 演示文案随语言重播，避免停在上一语言的半句。
    window.__sunaDemo?.restart();
  }

  function applyTheme() {
    root.dataset.theme = isDark() ? "dark" : "light";
    themeButton.setAttribute("aria-pressed", String(isDark()));
    themeButton.title = storage.get("suna-theme") === "dark" ? "Dark"
      : storage.get("suna-theme") === "light" ? "Light" : "Auto";
    applyShots();
  }

  langButton.addEventListener("click", () => {
    locale = locale === "en" ? "zh-Hans" : "en";
    applyLocale();
  });

  themeButton.addEventListener("click", () => {
    storage.set("suna-theme", isDark() ? "light" : "dark");
    applyTheme();
  });

  prefersDark.addEventListener("change", applyTheme);

  function detectPlatform(ua, maxTouchPoints) {
    const iPad = /Macintosh/i.test(ua) && maxTouchPoints > 1;
    if (/Windows NT/i.test(ua)) return "windows";
    if (/Mac OS X|Macintosh/i.test(ua) && !iPad) return "darwin";
    return "";
  }

  // Apple Silicon 与 Intel 的浏览器 UA 相同，无法区分，默认推荐 Apple Silicon。
  function detectArch(ua, platform) {
    if (platform === "darwin") return "arm64";
    if (platform === "windows") return /ARM64|aarch64/i.test(ua) ? "arm64" : "amd64";
    return "";
  }

  const platform = detectPlatform(navigator.userAgent, navigator.maxTouchPoints || 0);
  const arch = detectArch(navigator.userAgent, platform);

  const downloadState = {
    // version 从 Releases 页的 latest 重定向读出；失败时用 fallbackVersion。
    version: fallbackVersion,
    // chosen 记录用户在每个卡片里手动选过的架构，避免每次重绘回退。
    chosen: {},
    render() {
      for (const card of document.querySelectorAll(".download")) {
        const link = card.querySelector("[data-download]");
        const os = link.dataset.download;
        const current = os === platform;
        card.querySelector(".badge").hidden = !current;
        card.classList.toggle("current", current);
        const fallback = current && arch ? arch : "amd64";
        const wantArch = this.chosen[os] || fallback;
        for (const button of card.querySelectorAll(".arch button")) {
          button.setAttribute("aria-pressed", String(button.dataset.arch === wantArch));
        }
        const table = messages[locale];
        const base = os === "darwin" ? table.downloadDmg : table.downloadSetup;
        const name = this.assetName(os, wantArch);
        link.href = name;
        link.textContent = base;
        link.title = this.version + " · " + (os === "darwin" ? "dmg" : "exe");
      }
    },
    // assetName 按 MyGo 的产物命名拼直链，不需要 API。
    assetName(os, wantArch) {
      const file = os === "darwin"
        ? `suna-${this.version.slice(1)}-${wantArch}.dmg`
        : `suna-setup-${this.version.slice(1)}-${wantArch}.exe`;
      return downloadBase + this.version + "/" + file;
    },
  };

  for (const button of document.querySelectorAll(".arch button")) {
    button.addEventListener("click", () => {
      const card = button.closest(".download");
      const os = card.querySelector("[data-download]").dataset.download;
      downloadState.chosen[os] = button.dataset.arch;
      downloadState.render();
    });
  }

  // 读仓库里的 suna-app-info.json 拿当前版本；失败时用 fallbackVersion。
  async function loadLatest() {
    try {
      const response = await fetch(infoURL, { cache: "no-cache" });
      if (!response.ok) return;
      const info = await response.json();
      if (typeof info.version === "string" && /^\d+\.\d+\.\d+/.test(info.version)) {
        downloadState.version = "v" + info.version;
        downloadState.render();
      }
    } catch {
      // 离线或读取失败时保留 fallbackVersion 拼出的直链。
    }
  }

  // 滚动出现：只做一次淡入，尊重减少动态效果。
  function setupReveal() {
    const items = [...document.querySelectorAll(".reveal")];
    if (reducedMotion.matches || !("IntersectionObserver" in window)) {
      for (const item of items) item.classList.add("visible");
      return;
    }
    const observer = new IntersectionObserver((entries) => {
      for (const entry of entries) {
        if (!entry.isIntersecting) continue;
        entry.target.classList.add("visible");
        observer.unobserve(entry.target);
      }
    }, { rootMargin: "0px 0px -8% 0px", threshold: 0.05 });
    for (const item of items) observer.observe(item);
  }

  // 首屏演示：打字 → 发送 → 工具行 → 逐字回复 → 审批卡。
  // 减少动态时直接展示完整对话。
  function setupDemo() {
    const demo = document.getElementById("demo");
    if (!demo) return;
    const typed = document.getElementById("demo-typed");
    const placeholder = document.getElementById("demo-placeholder");
    const send = demo.querySelector(".demo-send");
    const reply = demo.querySelector(".typed-reply");
    const nodes = [...demo.querySelectorAll("[data-anim]")];
    const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

    const show = (name) => {
      for (const node of nodes) {
        if (node.dataset.anim === name) node.classList.add("on");
      }
    };
    const reset = () => {
      demo.classList.add("animating");
      for (const node of nodes) node.classList.remove("on");
      if (reply) reply.textContent = "";
      if (typed) typed.textContent = "";
      placeholder?.classList.remove("hide");
      send?.classList.remove("ready");
    };

    let run = 0;
    async function play() {
      const current = ++run;
      const alive = () => current === run;
      reset();
      await sleep(420);
      const question = messages[locale].demoUser;
      for (let i = 1; i <= question.length; i++) {
        if (!alive()) return;
        if (typed) typed.textContent = question.slice(0, i);
        placeholder?.classList.add("hide");
        send?.classList.add("ready");
        await sleep(26);
      }
      await sleep(320);
      if (!alive()) return;
      // 发送：气泡出现，输入框清空。
      show("user");
      if (typed) typed.textContent = "";
      placeholder?.classList.remove("hide");
      send?.classList.remove("ready");
      await sleep(560);
      if (!alive()) return;
      show("tools");
      await sleep(700);
      if (!alive()) return;
      // 回复逐字打出，像流式输出。
      show("reply");
      const answer = messages[locale].demoAssistant;
      for (let i = 1; i <= answer.length; i++) {
        if (!alive()) return;
        if (reply) reply.textContent = answer.slice(0, i);
        await sleep(12);
      }
      await sleep(420);
      if (!alive()) return;
      show("approval");
      // 停在审批卡上，不循环重播。
    }

    window.__sunaDemo = {
      restart() {
        if (reducedMotion.matches) {
          demo.classList.remove("animating");
          for (const node of nodes) node.classList.add("on");
          if (typed) typed.textContent = "";
          if (reply) reply.textContent = messages[locale].demoAssistant;
          return;
        }
        play();
      },
    };
    window.__sunaDemo.restart();
  }

  applyLocale();
  applyTheme();
  setupReveal();
  setupDemo();
  loadLatest();
})();
