package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/runtime"
	"github.com/alanchenchen/suna-app/internal/version"
)

// modelsResult 是 config.discoverModels 的异步结果。
//
// 结果通过 config.models_result 通知回传，只发给发起请求的连接；
// 模型向导需要它来填充候选列表。
type modelsResult struct {
	Provider string
	Models   []string
	Error    string
}

// modelResults 保留主连接的通知缓存；它不参与请求关联。
var modelResults sync.Map

// HandleModelsResult 处理 config.models_result 通知。
func (a *App) HandleModelsResult(params protocol.ModelsResultParams) {
	modelResults.Store(params.Provider, modelsResult{
		Provider: params.Provider,
		Models:   params.Models,
		Error:    params.ErrorMessage,
	})
	a.notify()
}

// ModelsFor 返回某个 provider 最近一次发现到的模型列表。
func ModelsFor(provider string) (models []string, errMessage string, ok bool) {
	value, found := modelResults.Load(provider)
	if !found {
		return nil, "", false
	}
	result := value.(modelsResult)
	return result.Models, result.Error, true
}

// ClearModelsFor 清除某个 provider 的发现结果，用于重新拉取。
func ClearModelsFor(provider string) {
	modelResults.Delete(provider)
}

// SupportsModelDiscovery 要求 Runtime 声明完整的异步发现接口。
func SupportsModelDiscovery(c protocol.Catalog) bool {
	return c.HasMethod(protocol.MethodConfigDiscover) &&
		c.HasNotification(protocol.NotifyConfigModelsResult) && c.HasMethod(protocol.MethodDaemonStatus)
}

// DiscoverModelsAndWait 仅用已保存的 provider 配置发起发现。通知没有请求 ID，
// 只发回请求所在的连接；每次用短连接只发一次请求，防止同 provider 的
// 并发请求、关闭向导或超时重试误收上一次的迟到结果。
func (a *App) DiscoverModelsAndWait(ctx context.Context, hello *protocol.HelloResult, provider string) ([]string, error) {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return nil, fmt.Errorf("provider is required")
	}
	a.mu.RLock()
	mainConn, current := a.conn, a.hello
	a.mu.RUnlock()
	if mainConn == nil || hello == nil || current != hello {
		return nil, errNotConnected
	}
	if !SupportsModelDiscovery(hello.Catalog) {
		return nil, fmt.Errorf("runtime does not support model discovery")
	}
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(a.life, cancel)
	defer stop()
	defer cancel()
	// 主连接断开时同时结束状态查询、拨号或发现请求，不等到 UI 超时。
	go func() {
		select {
		case <-mainConn.Closed():
			cancel()
		case <-ctx.Done():
		}
	}()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var status protocol.DaemonStatusResult
	if err := mainConn.CallInto(ctx, protocol.MethodDaemonStatus, nil, &status); err != nil {
		return nil, err
	}
	// 只连接 Runtime 公共状态提供的 loopback IP；不猜测端口或重新启动 daemon。
	host, _, err := net.SplitHostPort(status.TCPEndpoint)
	if err != nil || !net.ParseIP(host).IsLoopback() {
		return nil, fmt.Errorf("runtime did not return a loopback TCP endpoint")
	}
	conn, discoveryHello, err := runtime.Dial(ctx, status.TCPEndpoint, "Suna", version.Current())
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopClose()
	if !SupportsModelDiscovery(discoveryHello.Catalog) {
		return nil, fmt.Errorf("runtime does not support model discovery")
	}

	// 提交请求前开始订阅；Runtime 可能先发送通知，再返回 processing。
	result := make(chan protocol.ModelsResultParams, 1)
	conn.OnNotification(func(n protocol.Notification) {
		if n.Method != protocol.NotifyConfigModelsResult {
			return
		}
		var params protocol.ModelsResultParams
		if json.Unmarshal(n.Params, &params) != nil || params.Provider != provider {
			return
		}
		select {
		case result <- params:
		default:
		}
	})
	var ack struct {
		Status string `json:"status"`
	}
	if err := conn.CallInto(ctx, protocol.MethodConfigDiscover, protocol.DiscoverModelsParams{Provider: provider}, &ack); err != nil {
		return nil, err
	}
	if ack.Status != "processing" {
		return nil, fmt.Errorf("runtime did not accept model discovery")
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-mainConn.Closed():
		return nil, errNotConnected
	case <-conn.Closed():
		return nil, fmt.Errorf("model discovery connection closed")
	case params := <-result:
		if connectionClosed(mainConn) {
			return nil, errNotConnected
		}
		if params.ErrorMessage != "" {
			return nil, fmt.Errorf("%s", params.ErrorMessage)
		}
		return params.Models, nil
	}
}
