# AGENTS.md

## 项目

Suna App 是 Suna Runtime 的官方桌面客户端：Go + [MyGo](https://github.com/egoist/mygo) 原生 UI（`CGO_ENABLED=0`，Metal / Direct3D 11），通过公开 TCP NDJSON protocol 连接本机已安装的 Runtime daemon。

Agent、Session、Guard、工具、记忆、Skill、MCP 与持久化全部在 Runtime；App 只展示与交互，不执行模型、不持有凭据、不保存第二份会话数据。

独立仓库、独立技术栈、独立构建与发版线。目标平台 macOS 与 Windows；Linux 不发布，移动端不在范围内。

```text
Suna App ── public TCP NDJSON protocol ──> Installed Suna Runtime daemon
```

## 分层

依赖严格向下，任何层不得 import 上层。

```text
main.go        应用生命周期、窗口、菜单（只接线）
internal/ui    MyGo 视图、主题、宠物、动效
internal/app   跨层编排：连接、重连、会话归属、更新
internal/session       Session catalog、attach/detach、会话方法
internal/timeline      时间线状态机：delta、工具、Guard、run
internal/runtime       Runtime 发现、启动、TCP 客户端、安装与卸载
internal/protocol      公开 wire 类型与方法名（纯数据）
internal/version       构建版本
```

| 层 | 拥有 | 不得拥有 |
|---|---|---|
| `protocol` | 公开 wire 类型、method 名 | 业务逻辑、重试 |
| `runtime` | 进程发现、启动、framing、安装、卸载 | session / agent 语义 |
| `session` | catalog、attach/detach、会话方法 | 时间线渲染 |
| `timeline` | delta 合并、工具行、Guard/AskUser、run | 连接生命周期 |
| `app` | 跨层编排、重连、当前会话、更新 | 渲染 |
| `ui` | 视图、主题、动效 | 业务状态 |

## 架构规则

- 不得 import、vendor 或复制 Runtime 的 `internal/`；只依赖公开 CLI、transport 与 protocol。
- 不引入 Gateway / HTTP / SSE / WebSocket / WebView 转发层；App 直连 Runtime TCP。
- 跨层语义只能通过公开 protocol 演进；Runtime 不可用、不兼容、capability 缺失必须清晰失败，禁止静默 fallback、伪造状态或猜测兼容。
- 能力门控只看 `runtime.hello` 的 `catalog`，不按版本号推断功能。
- 只接受 loopback endpoint：TCP 无 TLS 无认证，仅面向可信本机进程。
- 断线或退出不得取消 Runtime run；重连重新 `suna serve --json` 再 attach，并以权威快照恢复。
- UI 只消费结构化字段；状态、错误、retry、resume、usage 必须来自 protocol 字段，不解析自由文本。
- 单实例：第二次启动聚焦已有窗口。

## 资源与清理

- App 不建第二份 Runtime 配置；窗口状态、语言偏好、崩溃日志走 MyGo 平台目录。更新不留持久标记或下载缓存。
- 会话、cwd、模型选择等状态全部从 Runtime 读回。
- 托管 Runtime 位于 `~/.suna/suna`（Windows `suna.exe`），与 TUI 共用数据目录；替换前须验证所连进程归属与退出。
- 用户自装 Runtime（`PATH` 或常见位置）不得触碰。
- 安装、更新、卸载各一条主路径，复用平台与 MyGo 机制。条件不满足就保留现状并提示，不加后台补偿、强停或猜测式清理；保留产物验签、归属与占用核验。
- 卸载只清理已知 App 文件与有安装收据且未在使用的托管 Runtime；默认保留共享 `.suna`，明确勾选并再次确认才删，静默卸载不删。
- 不打包字体与图标字体；图标用 SVG 路径或系统符号。

## 性能

- 常驻空窗与长任务 `phys_footprint` 目标 < 100 MB；启动峰不计入，但必须回落。
- 时间线用 `ui.List` 虚拟化；切换会话释放旧历史与渲染引用；未变化的历史投影跨帧复用。
- 压缩由 Runtime 管理：`applied` 后只更新用量并提示，不改写聊天记录，不重新 attach。
- 按公开顺序合并已批量发送的 delta，不额外延迟正文。

## 开发规则

- 单文件尽量 ≤ 700 行，接近上限按职责拆分。
- 重要逻辑写中文注释；注释只解释“为什么”，不复述代码在做什么，能删就删；提示词模板用英文。
- 网络边界显式类型与校验；避免隐式 JSON 假设与无边界全局状态。
- 始终处理 loading、empty、error、disconnected、permission、unsupported。
- idiomatic Go：`context.Context`、明确 timeout、取消、有限缓冲、backpressure、可分类错误；每个 goroutine 能说明启动者、退出条件、channel 所有者与锁。
- 默认值、超时、路径、监听地址、权限规则集中在所属层。
- 优先复用 Go 标准库与 MyGo 内置能力，不重写已有实现：路径用 `path/filepath`（`VolumeName`、`FromSlash`、`Join`），字符串用 `strings`（`Cut`、`CutPrefix`、`FieldsFuncSeq`），切片用 `slices`（`Contains`、`Clone`、`SortFunc`），JSON 用 `encoding/json`；UI 控件、动效、无障碍、剪贴板、文件拖放、菜单先查 MyGo 是否已有。手写前先说明标准库为何不满足（如需要跨平台语义而运行时平台不同）。
- 不加旧逻辑兜底，除非有迁移需求并注释说明；不为假想扩展预建 interface 或抽象。
- 公开仓库不得出现真实或仿真的凭据、私有 provider、内部域名、模型 ref；用 `<API_KEY>`、`example-provider`、`https://api.example.com` 等占位符。

## UI 原则

- 个人通用 Agent，不是 coding / office agent；默认 720×860，可调整，正文限宽。
- 打开即对话，第一条消息才建会话。
- 低心智负担：cwd、protocol、Guard、MCP 收进「高级」并默认折叠。
- 简洁但不简陋：排版与灰阶建立层级；助手回复开放排版，用户消息轻量气泡。
- 过程精简：单条工具给摘要，连续同类才合组；思考与子任务按需展开。
- 决策显眼：Guard 与 AskUser 是唯一有视觉重量的元素，内嵌就地决策，不得自动批准、隐藏或绕过。
- 状态用文字 + 图标 + 颜色共同表达；键盘可达、焦点可见、有屏幕阅读器标签。
- 动效克制，遵循 reduced motion；非活动或隐藏窗口不调度动画帧。
- 每完成一项 UI 功能，必须渲染 UI 图确认实际效果符合预期（文案、对齐、间距、层级、空/错状态），不能只看测试通过就交付；图确认后再清理。

## 测试与提交前检查

```bash
gofmt -l .
go vet ./...
go test ./...
go build ./...
git diff --check
git status --short
```

涉及并发、协议连接或取消时补 `go test -race ./...`。

- 测试离线、快速、确定；用 fake Runtime 或公开 protocol fixtures，不依赖私有包、真实网络、模型或凭据。
- 需要真实 Runtime 的测试标 `integration`，不进默认测试。
- 测试与被测文件同目录，`*_test.go`，标准 `testing`，不引入 assertion framework。
- 视图优先用 `ui.Tester` 无窗口测试语义文本，避免像素快照。
- 核心状态逻辑（事件、状态机、delta 合并、重连）必须有测试。

## Git

英文 Conventional Commits：`type(scope): imperative summary`。

- type：`feat`、`fix`、`refactor`、`perf`、`docs`、`test`、`chore`；scope 用 `runtime`、`session`、`timeline`、`ui`、`app`、`protocol`、`release`、`docs`。
- summary 小写开头、不加句号，不写「update」，不用中文堆细节。
- 重要 feature、安全行为、协议变更、兼容迁移、跨层改动写英文 body：意图、关键行为、兼容影响、用户可见变化。
- 不兼容变更用 `!` 并在 body 末尾写 `BREAKING CHANGE:`。
- 一个提交只做一件可 review 的事，不混 UI、协议、生成物与无关重构。

## 发版

- App 独立 SemVer tag；版本在提交时就写死在仓库里，CI 不改写任何文件。App 与 Runtime 不共用版本号。
- 发版只改三个文件并提交：`CHANGELOG.md` 写 `## x.y.z` 段（同时进更新清单和 Release 正文）、`suna-app-info.json` 写本版本验收过的 Runtime 版本、`mygo.json` 的 `version`。然后打 tag 推上去，CI 校验四处一致后构建。
- 配套 Runtime 选本次实际验收的官方稳定 Release；不用本地 `dev`、未发布或预发布构建。本机版本不合适就选最新稳定版并重新验证。发版前确认具体 tag，不在 CI 动态取 `latest`。
- tag 只标记版本。CI 校验四个目标的官方产物与公开握手，并把 `suna-app-info.json` 与安装包一起发布；App 更新后读自己版本的那一份判断是否升级 Runtime。普通启动不自动更新运行组件、不替换自装 Runtime、不强停 daemon。
- tag 用 annotated（保留打 tag 的人与时间），正文只写一句中文摘要（如 `发布 0.2.0：模型设置与压缩提示`），便于 `git tag -n` 和 GitHub tag 列表回溯。正文不参与发布，CI 不读它；发布说明一律以 `CHANGELOG.md` 为准。
- `CHANGELOG.md` 必须中文、面向用户：只写能感知的变化（新功能、行为变化、修复、升级注意），不写内部重构、文件路径或提交号。标题用 `## x.y.z`（可加 `-rc.1` 预发布后缀），新版本加在最上面；同一文件累积所有版本，MyGo 按标题切出当前版本段。缺当前版本段会让构建失败。
- 配套版本用于托管安装、更新提示与验收，不是最低版本要求；兼容性仍看能力清单，当前版本从 `runtime.hello` 读。
- 代发版时先按改动范围建议版本号，用户确认后才创建 tag 与推送。
- 发版前确认：`git status --short`、`git diff --check`、完整质量命令、release build dry run。
- 先推主分支再推 tag：`git push origin main`，`git push origin vX.Y.Z`。
- `v*` tag 触发 GitHub Actions：四目标构建、`checksums.txt`、GitHub Release。
- Release notes 声明验收的 Runtime 版本与所需能力；有最低版本要求时单独说明，不把配套版本当最低版本。
- protocol breaking change 先发有迁移说明的 Runtime，再发兼容 App；不得用静默 fallback 掩盖不兼容。
- 发版后只确认远端 tag 与 assets；不默认依赖 `gh` CLI 查 workflow。
