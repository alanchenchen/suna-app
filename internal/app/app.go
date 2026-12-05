// Package app 编排 Runtime 连接、Session 归属与时间线状态，供 UI 直接消费。
//
// 它是唯一持有跨层状态的地方：UI 只读 App 的字段与调用它的方法，不自己
// 维护连接、重连或事件路由。业务语义仍全部来自 Runtime protocol。
package app

import (
	"context"
	"sync"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/internal/timeline"
)

// Status 是 App 与 Runtime 的连接状态。
type Status string

const (
	// StatusConnecting 正在发现或启动 Runtime。
	StatusConnecting Status = "connecting"
	// StatusReady 已连接并完成握手。
	StatusReady Status = "ready"
	// StatusDisconnected 连接已断开，正在重连。
	StatusDisconnected Status = "disconnected"
	// StatusNotInstalled 本机没有 Runtime，需要引导安装。
	StatusNotInstalled Status = "not_installed"
	// StatusIncompatible Runtime 存在但 protocol 不兼容。
	StatusIncompatible Status = "incompatible"
	// StatusFailed 重连耗尽或不可恢复错误。
	StatusFailed Status = "failed"
)

// Failure 是面向 UI 的失败描述。
type Failure struct {
	Status  Status
	Message string
	// Retryable 表示可以重试连接。
	Retryable bool
}

// App 是 UI 的唯一数据源。
//
// 并发：所有导出方法可在任意 goroutine 调用。onChange 回调在状态变化时触发，
// UI 只据此请求重绘，不应在回调中发起 RPC 或执行连接/会话变更。
type App struct {
	mu sync.RWMutex

	status    Status
	failure   *Failure
	hello     *protocol.HelloResult
	selection runtimeSelection
	update    RuntimeUpdateState
	starting  bool

	conn       *runtime.Conn
	config     *protocol.ConfigParams
	memories   []protocol.MemoryItem
	skills     []protocol.SkillInfo
	mcpServers []protocol.MCPServerInfo
	sessions   *session.Store
	timeline   *timeline.Timeline
	control    *timeline.Controller

	onChange func()

	// gate 串行化连接、重连、会话变更和托管更新；等待者可以通过 context 退出。
	gate chan struct{}
	// life 属于 App 而非 Connect 调用方。watchCancel 仅取消当前连接的监听，
	// 用于手动重试接管自动重连；两种取消均不向 Runtime 发送 agent.cancel。
	life        context.Context
	cancelLife  context.CancelFunc
	watchCancel context.CancelFunc
	// restoreRecent 只在首次连接后允许按最近活动恢复，之后以用户选择为准。
	restoreRecent bool

	discoverRuntime    func() string
	launchRuntime      func(context.Context, string) (runtime.ServeResult, error)
	observeRuntime     func(int) (runtimeProcess, error)
	readRuntimeVersion func(context.Context, string) (string, error)
	// pairedRuntimeTag 来自当前 App 版本的 release 元信息，连接后异步读一次。
	pairedRuntimeTag string
	pairedTagOnce    sync.Once
	readPairedTag    func(context.Context, string) string
	installUpdate    func(context.Context, func(runtime.InstallProgress), func() error) error
	updateExitLimit  time.Duration
	// endpointOverride 仅供测试注入 fake Runtime；每次连接都重新读取。
	endpointOverride string
}

// New 创建未连接的 App。
func New() *App {
	life, cancel := context.WithCancel(context.Background())
	return &App{
		status:             StatusConnecting,
		timeline:           timeline.New(),
		gate:               make(chan struct{}, 1),
		life:               life,
		cancelLife:         cancel,
		discoverRuntime:    runtime.Discover,
		launchRuntime:      runtime.Launch,
		observeRuntime:     observeRuntimeProcess,
		readRuntimeVersion: runtime.ReadManagedVersion,
		readPairedTag:      runtime.FetchPairedTag,
		installUpdate:      installRuntimeUpdate,
		updateExitLimit:    runtimeUpdateExitTimeout,
	}
}

// SetOnChange 注册状态变化回调；回调必须快速返回。
func (a *App) SetOnChange(fn func()) {
	a.mu.Lock()
	a.onChange = fn
	a.mu.Unlock()
}

func (a *App) notify() {
	a.mu.RLock()
	fn := a.onChange
	if a.life.Err() != nil {
		fn = nil
	}
	a.mu.RUnlock()
	if fn != nil {
		fn()
	}
}

// Status 返回当前连接状态。
func (a *App) Status() Status {
	a.mu.RLock()
	status := a.status
	a.mu.RUnlock()
	return status
}

// Failure 返回最近一次失败描述；成功时返回 nil。
func (a *App) Failure() *Failure {
	a.mu.RLock()
	failure := a.failure
	a.mu.RUnlock()
	return failure
}

// Hello 返回握手结果，未连接时为 nil。
func (a *App) Hello() *protocol.HelloResult {
	a.mu.RLock()
	hello := a.hello
	a.mu.RUnlock()
	return hello
}

// Sessions 返回 Session catalog。
func (a *App) Sessions() *session.Store {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.sessions
}

// Timeline 返回时间线状态。
func (a *App) Timeline() *timeline.Timeline {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.timeline
}

// Control 返回当前连接的 Agent 控制器，未连接时为 nil。
func (a *App) Control() *timeline.Controller {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.control
}

// RuntimeManaged 只报告连接时是否选中了 App 托管安装文件，不证明 daemon 归属。
func (a *App) RuntimeManaged() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.selection.managed != nil
}

// RuntimeManagedDaemonVerified 返回缓存的身份验证结果。若 RuntimeManaged 为 true 而
// 此方法为 false，则 daemon 尚未验证，不代表它一定由外部安装启动。
func (a *App) RuntimeManagedDaemonVerified() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.selection.daemonVerified(a.status, a.conn)
}

// RuntimeBinary 返回本次连接使用的 Runtime 可执行文件路径，未连接时为空。
//
// 只用于展示位置（如设置页打开所在目录），不参与发现或启动决策。
func (a *App) RuntimeBinary() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.selection.binary
}

func (a *App) setStatus(status Status, failure *Failure) {
	a.mu.Lock()
	if a.life.Err() != nil {
		a.mu.Unlock()
		return
	}
	a.status = status
	a.failure = failure
	a.mu.Unlock()
	a.notify()
}

// NotifyChange 请求 UI 重绘；供 UI 层在本地状态变化时调用。
func (a *App) NotifyChange() { a.notify() }

// CurrentSessionID 返回当前选择的会话 ID；断线时保留该选择以便重连。
//
// UI 用它推导附件目录（~/.suna/attachments/<sessionID>/），
// 保证 App 存的图片与 TUI 共用同一套会话生命周期。
func (a *App) CurrentSessionID() string {
	a.mu.RLock()
	sessions := a.sessions
	a.mu.RUnlock()
	if sessions == nil {
		return ""
	}
	return sessions.CurrentID()
}
