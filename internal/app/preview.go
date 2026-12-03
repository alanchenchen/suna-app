package app

import "github.com/alanchenchen/suna-app/internal/protocol"

// 测试与预览用的状态注入。
//
// 生产代码通过连接生命周期改变状态；这里的入口供无窗口渲染、
// 视图测试与端到端测试构造特定状态，避免为了测试而伪造整条连接链路。

// SetStatusForPreview 直接设置连接状态与失败描述。
//
// 仅供测试与视图预览使用：它跳过真实的发现、启动与握手流程，
// 因此不能在应用运行路径上调用。
func (a *App) SetStatusForPreview(status Status, failure *Failure) {
	a.setStatus(status, failure)
}

// SetEndpointForTest 让连接与重连跳过发现与启动，直接连接指定地址。
//
// 仅供测试使用：配合 internal/fakeruntime 驱动完整的协议流程。
func (a *App) SetEndpointForTest(endpoint string) {
	a.mu.Lock()
	a.endpointOverride = endpoint
	a.mu.Unlock()
}

// SetConfigForTest 注入配置，供视图测试构造“有模型 / 无模型”场景。
//
// 仅供测试使用：真实路径通过 LoadConfig 从 Runtime 读取。
func (a *App) SetConfigForTest(config *protocol.ConfigParams) {
	a.mu.Lock()
	a.config = config
	a.mu.Unlock()
}

// SetMCPServersForTest 注入 MCP server 列表，供状态合并测试使用。
func (a *App) SetMCPServersForTest(servers []protocol.MCPServerInfo) {
	a.mu.Lock()
	a.mcpServers = servers
	a.mu.Unlock()
}
