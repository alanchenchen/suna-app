package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// ProcessObservation 只观察 Launch 返回的单个 PID，不启动或终止进程。
// Windows 保留 OS handle；Darwin 用进程启动时间校验镜像查询，等待退出仍需 PID 消失。
type ProcessObservation struct {
	mu        sync.Mutex
	probe     func() (bool, error)
	imagePath func() string
	forget    func()
}

// IsManagedUpdateTarget 只认安装器的确切路径，不将 PATH 别名或符号链接目标当作安装位置。
func IsManagedUpdateTarget(binary string) bool {
	return binary != "" && binary == managedBinaryPath()
}

// ObserveProcess 必须在获得可信 PID 时调用，而不是等到准备替换二进制时才调用。
func ObserveProcess(pid int) (*ProcessObservation, error) {
	if pid <= 0 || int64(pid) > 1<<31-1 {
		return nil, fmt.Errorf("invalid runtime PID %d", pid)
	}
	probe, imagePath, forget, err := observePID(pid)
	if err != nil {
		return nil, fmt.Errorf("observe runtime PID %d: %w", pid, err)
	}
	return &ProcessObservation{probe: probe, imagePath: imagePath, forget: forget}, nil
}

// MatchesExecutable 仅在原进程仍运行、OS 镜像路径与选中的规范路径一致，且仍为
// 原先捕获的常规文件时返回 true。未知身份与不匹配均返回 false。
func (p *ProcessObservation) MatchesExecutable(binary string, selected os.FileInfo) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.probe == nil || p.imagePath == nil || selected == nil || !selected.Mode().IsRegular() || !filepath.IsAbs(binary) {
		return false
	}
	if exited, err := p.probe(); exited || err != nil {
		return false
	}
	image := p.imagePath()
	if !filepath.IsAbs(image) {
		return false
	}
	target, err := filepath.EvalSymlinks(binary)
	if err != nil {
		return false
	}
	canonical, err := filepath.EvalSymlinks(image)
	if err != nil || canonical != target {
		return false
	}
	// 用原始镜像路径取文件身份，不能把已变成符号链接的镜像路径当成证据。
	file, err := os.Lstat(image)
	if err != nil || !file.Mode().IsRegular() || !os.SameFile(selected, file) {
		return false
	}
	exited, err := p.probe()
	return err == nil && !exited
}

// Exited 只有在 OS 确认进程不存在或已经退出时才返回 true。
func (p *ProcessObservation) Exited() (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.probe == nil {
		return false, errors.New("runtime process observation is closed")
	}
	return p.probe()
}

// Wait 等待进程自然退出；超时、取消及无法查询进程都不是退出证明。
func (p *ProcessObservation) Wait(ctx context.Context) error {
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		exited, err := p.Exited()
		if err != nil || exited {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Close 仅释放观察资源，不影响被观察进程。
func (p *ProcessObservation) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.forget != nil {
		p.forget()
	}
	p.probe, p.imagePath, p.forget = nil, nil, nil
}
