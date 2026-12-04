package app

import (
	"context"

	"github.com/alanchenchen/suna-app/internal/runtime"
)

// InstallPhase 是 Runtime 安装阶段，供 UI 渲染进度。
//
// 这是 app 对 runtime 的类型收口：ui 不直接依赖 runtime 包。
type InstallPhase = runtime.InstallPhase

// InstallProgress 是 Runtime 安装进度快照。
type InstallProgress = runtime.InstallProgress

// 安装阶段常量，与 runtime 保持一致。
const (
	InstallDetecting = runtime.InstallDetecting
	InstallDownload  = runtime.InstallDownload
	InstallVerify    = runtime.InstallVerify
	InstallUnpack    = runtime.InstallUnpack
	InstallDone      = runtime.InstallDone
)

// InstallRuntime 安装配套 Runtime。只在没有任何 Runtime 时调用。
func (a *App) InstallRuntime(ctx context.Context, onProgress func(InstallProgress)) error {
	installer := runtime.NewInstaller()
	installer.OnProgress = onProgress
	return installer.Install(ctx)
}
