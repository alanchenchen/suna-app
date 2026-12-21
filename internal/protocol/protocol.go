// Package protocol 定义 Suna Runtime 公开协议的传输层类型。
//
// 它只镜像 docs/tcp-client.md 与 docs/protocol.md 已文档化的 schema，
// 不 import Runtime 内部包。字段名与 JSON 一一对应，未知字段一律忽略，
// 以保证 Runtime 协议向前兼容时 App 不会因新增字段而失败。
package protocol

import (
	"encoding/json"
	"slices"
)

// Request 是客户端发起的 JSON-RPC request。
// id 必须是整数：Runtime 当前不支持 string id。
type Request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// Response 是 Runtime 对某个 request 的应答。
// result 与 error 互斥：客户端必须按 id 匹配，不得假设顺序。
type Response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *RPCError       `json:"error,omitempty"`
}

// RPCError 是 Runtime 的结构化错误。
// 客户端按 data.kind → data.reason → code 分支，message 只用于展示。
type RPCError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func (e *RPCError) Error() string {
	if e == nil {
		return ""
	}
	return e.Message
}

// ErrorData 是 RPCError.Data 的解析结果。
// Kind 是稳定分类，Reason 是细分原因，Retryable 表示稍后重试可能成功。
type ErrorData struct {
	Kind      string `json:"kind"`
	Reason    string `json:"reason"`
	Retryable bool   `json:"retryable"`
}

// Decode 解析 RPCError.Data；无法解析时返回零值，调用方按未知错误处理。
func (e *RPCError) Decode() ErrorData {
	var data ErrorData
	if e == nil || len(e.Data) == 0 {
		return data
	}
	_ = json.Unmarshal(e.Data, &data)
	return data
}

// Notification 是 Runtime 主动推送的通知。
// 它与 response 独立分发：没有 id、有 method 的消息即通知。
type Notification struct {
	JSONRPC string          `json:"jsonrpc"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// HelloResult 是 runtime.hello 的返回。
// Catalog 是能力清单，客户端据此门控；RuntimeVersion 仅用于展示与诊断。
type HelloResult struct {
	RuntimeVersion string  `json:"runtime_version"`
	Transport      string  `json:"transport"`
	Catalog        Catalog `json:"catalog"`
	Limits         Limits  `json:"limits"`
	// ContentSources 声明 agent.sendMessage 支持的内容来源，
	// 如 text / image_path / image_url。客户端据此门控输入能力。
	ContentSources map[string]bool `json:"content_sources,omitempty"`
}

// Catalog 是 Runtime 声明的公开能力目录。
type Catalog struct {
	Methods       []string `json:"methods"`
	Notifications []string `json:"notifications"`
	Features      []string `json:"features"`
}

// Catalog.Features 中 App 用于门控的稳定能力名。
//
// 认证方式只在 Anthropic 接口上生效，按 feature 分别开放，
// 不按模型名或 Runtime 版本猜测。
const (
	FeatureModelAuthModeBearer       = "config.model.auth_mode.bearer"
	FeatureModelAuthModeBoth         = "config.model.auth_mode.both"
	FeatureModelTemperature          = "config.model.temperature"
	FeatureAttachPendingInteractions = "session.attach.pending_interactions"
)

// HasMethod 报告 Runtime 是否声明了指定方法。
func (c Catalog) HasMethod(name string) bool { return slices.Contains(c.Methods, name) }

// HasNotification 报告 Runtime 是否声明了指定通知。
func (c Catalog) HasNotification(name string) bool { return slices.Contains(c.Notifications, name) }

// HasFeature 报告 Runtime 是否声明了指定细粒度能力。
func (c Catalog) HasFeature(name string) bool { return slices.Contains(c.Features, name) }

// Limits 是 Runtime 声明的资源上限。
type Limits struct {
	MaxToolResultBytes  *int `json:"max_tool_result_bytes,omitempty"`
	MaxSteeringMessages *int `json:"max_steering_messages,omitempty"`
	MaxSteeringBytes    *int `json:"max_steering_bytes,omitempty"`
	MaxImageBytes       *int `json:"max_image_bytes,omitempty"`
}
