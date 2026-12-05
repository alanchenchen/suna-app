<div align="center">

<img src="resources/icon.png" width="112" alt="Suna App 图标">

# Suna App

**Suna 的桌面客户端。**

[![下载](https://img.shields.io/badge/download-latest-7c6bb8?style=for-the-badge)](https://github.com/alanchenchen/suna-app/releases)
[![官网](https://img.shields.io/badge/website-live-7c6bb8?style=for-the-badge)](https://alanchenchen.github.io/suna-app/)
[![CI](https://img.shields.io/github/actions/workflow/status/alanchenchen/suna-app/ci.yml?style=for-the-badge&label=CI)](https://github.com/alanchenchen/suna-app/actions/workflows/ci.yml)

[![平台](https://img.shields.io/badge/platforms-macOS%20%7C%20Windows-6c6779)](#安装)
[![Go](https://img.shields.io/badge/go-1.27.4-00ADD8?logo=go&logoColor=white)](go.mod)
[![Coverage](https://img.shields.io/badge/coverage-81%25-7c6bb8)](docs/development.md#testing)
[![License](https://img.shields.io/badge/license-MIT-6c6779)](LICENSE)
[![Runtime](https://img.shields.io/badge/runtime-required-6c6779)](#suna-app-和-suna-runtime)

[English](README.md) · **简体中文**

</div>

---

Suna 是跑在你自己机器上的个人 Agent。Suna App 是和它对话的一种方式：一个原生桌面窗口，而不是终端。

## Suna App 和 Suna Runtime

Suna 分两部分：

- **Suna Runtime** —— 真正干活的后台进程。Agent、工具、记忆、MCP、Skill 和会话都在这里，有[自己的仓库](https://github.com/alanchenchen/suna)和自己的发版节奏。
- **Suna App** —— 图形客户端。它不含 Runtime，也不跑模型。

App 需要一个已安装的 Runtime。它通过公开的 TCP 协议连接 daemon；daemon 没在跑时，App 会用 `suna serve --json` 把它拉起来——就是终端版用的那个 daemon，不是另起一个。

两个客户端，一个 Runtime。App 和 TUI 读同一份 `~/.suna`，终端里开的会话在 App 里能看到，反过来也一样。

两者独立更新。App 有自己的 tag，Runtime 有自己的 tag；能不能配合，看 Runtime 握手时报告的能力清单，不看版本号是否匹配。如果本机完全没有 Runtime，App 可以把配套版本装到 `~/.suna/suna`；你自己装的那个不会被替换。

```text
┌──────────────┐   ┌──────────────┐
│  Suna App    │   │  TUI (suna)  │
└──────┬───────┘   └──────┬───────┘
       │ 公开 TCP NDJSON  │
       └─────────┬─────────┘
        ┌────────▼─────────┐        ┌──────────┐
        │  Suna Runtime    │◄──────►│  ~/.suna │
        │  agent · tools   │        └──────────┘
        └──────────────────┘
```

## 安装

去 [Releases](https://github.com/alanchenchen/suna-app/releases) 下载对应平台和架构的包：

| 平台 | 下载 | 安装方式 |
|---|---|---|
| **macOS** | `suna-<version>-<arch>.dmg` | 打开磁盘映像，把 `Suna.app` 拖进「应用程序」 |
| **Windows** | `suna-setup-<version>-<arch>.exe` | 运行安装程序，默认装到 `%LOCALAPPDATA%\Programs\Suna`，也可以换目录 |

需要 macOS 13 Ventura 或更新，以及 Windows 10 或 11。App 在 macOS 上用 Metal、Windows 上用 Direct3D 11 绘制，不依赖额外运行库。

`.tar.gz`、更新清单和 `.delta` 是给自动更新用的，不是首次安装入口。

**第一次打开可能会被系统拦一下。** macOS 目前是 ad hoc 签名，没有 Developer ID 和公证；Windows 没有 Authenticode。系统可能提示「来源不明」或要求你手动确认。自动更新包有 App 自己的签名校验，但那不等于操作系统信任发布者。

## 使用

窗口打开就是对话。第一条消息才会创建会话，所以不会留下一堆空聊天。有多段对话时左侧栏才出现，用来切换或新开。

- **聊天** —— Enter 发送，Shift+Enter 换行。图片可以直接粘贴或拖进来。
- **工具调用** —— 一行一个，连续的同类操作会合在一起。想看细节再展开思考和子任务。
- **审批** —— 需要你授权或回答时，卡片直接出现在对话里等你。
- **长任务** —— 可以切到别的会话继续聊，也可以中途补一句要求，或者直接停掉。跑完会告诉你这一轮花了多久。
- **模型** —— 输入框左边切换。服务商、模型和思考强度在 **设置 → 模型** 里配。

**设置 → 通用** 里是语言、工作目录边界、图片附件和版本；**设置 → 高级** 里是操作审批、记忆、Skill 和 MCP 服务。日常聊天基本不用碰。

## 数据和卸载

App 和终端版 Suna 共用 `~/.suna` 里的会话、配置和附件，App 不另存一份。App 托管的 Runtime 也在那儿（`suna`，Windows 是 `suna.exe`）。

App 自己的文件在系统目录：

| | macOS | Windows |
|---|---|---|
| 窗口状态 | `~/Library/Application Support/Suna/` | `%APPDATA%\Suna\` |
| 语言 | `com.alanchenchen.suna` 系统偏好 | `%APPDATA%\Suna\` |
| 崩溃日志 | `~/Library/Logs/Suna/` | `%APPDATA%\Suna\logs\` |

卸载：

- **macOS** —— 菜单栏 Suna →「卸载 Suna…」。直接拖进废纸篓只会删掉 App 本体。
- **Windows** —— 「设置 → 已安装的应用」，或者运行安装目录里的 `Uninstall.exe`。

卸载会清掉 App 本体、已知偏好和日志，并移除**能确认是 App 装的、而且现在没在用**的 Runtime。自装的、或者认不出来路的，一律留着。

`~/.suna` 默认不动。只有你主动勾上「同时删除共享数据」、再确认一次，才会删——那里面是和终端版共用的会话、配置、凭据和附件。Windows 静默卸载永远不会删这些。

## 常见问题

<details>
<summary><b>需要另外装 Suna Runtime 吗？</b></summary>

需要，App 只是个客户端，安装包里没有 Runtime。如果你已经在用终端版，那就已经有了；如果本机没有，App 会引导安装配套版本。
</details>

<details>
<summary><b>更新 App 会动我的 Runtime 吗？</b></summary>

只有 App 更新后那次重启，会尝试把旧的托管 Runtime 升到配套版本；它正忙或者没法安全更新，就保留旧版。平时启动不检查组件更新，自装的 Runtime 也不碰。
</details>

<details>
<summary><b>能和终端版一起用吗？</b></summary>

能。两边连的是同一个 daemon，读的是同一份 `~/.suna`。关掉 App 不会取消终端里正在跑的任务，终端也能在 App 开着的时候继续用。
</details>

<details>
<summary><b>窗口里那个小机器人是什么？</b></summary>

状态指示器。空闲会眨眼，思考时眯起眼睛，运行中眼睛轻轻呼吸，完成时眯成笑眼。系统开了「减少动态效果」、窗口不在前台或被遮挡时，它就不动。
</details>

<details>
<summary><b>为什么提示应用内更新不可用？</b></summary>

开发构建、未签名构建，或者装在只读目录里的 App 都没法自己更新。请用正式发布版，并装在你有写权限的位置。
</details>

## 开发

需要 Go 1.27.4+，以及本机已安装的 Suna Runtime。

```bash
go tool mygo dev      # 热更新开发
go run .              # 直接运行
go test ./...         # 离线测试
go vet ./...
go tool mygo build    # 打包
```

架构、测试约定、发版流程和官网都在 [`docs/`](docs/) 里。

## 技术栈

| | |
|---|---|
| **语言和 UI** | Go + [MyGo](https://github.com/egoist/mygo) 原生 UI，纯 Go、`CGO_ENABLED=0`，GPU 绘制 |
| **文本** | 系统文本引擎（Core Text / DirectWrite）和系统字体，不打包字体 |
| **富文本** | `ui/markdown`，为 LLM 流式回复写的 |
| **协议** | JSON-RPC over TCP NDJSON，第一条请求必须是 `runtime.hello` |
| **平台** | macOS 13+ 和 Windows 10+ |

## 参与贡献

欢迎提 issue 和 PR。提交前请跑一遍 [`docs/development.md`](docs/development.md#commit-checks) 里的检查，并保持 [`docs/architecture.md`](docs/architecture.md) 的分层规则。

## License

MIT。见 [LICENSE](LICENSE)。
