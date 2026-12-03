package app

import (
	"encoding/json"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// 未连接时调用会话方法必须清晰失败，不能静默。
func TestSessionOpsRequireConnection(t *testing.T) {
	a := New()
	ctx := t.Context()

	if err := a.StartChat(ctx, ""); err == nil {
		t.Fatal("StartChat without connection: error = nil, want error")
	}
	if err := a.NewChat(ctx, ""); err == nil {
		t.Fatal("NewChat without connection: error = nil, want error")
	}
	if err := a.SwitchChat(ctx, "s1"); err == nil {
		t.Fatal("SwitchChat without connection: error = nil, want error")
	}
	if err := a.ClearChat(ctx); err == nil {
		t.Fatal("ClearChat without connection: error = nil, want error")
	}
	if err := a.Restore(ctx); err == nil {
		t.Fatal("Restore without connection: error = nil, want error")
	}
}

// 状态变化必须触发回调，否则 UI 不会重绘。
func TestStatusChangeNotifies(t *testing.T) {
	a := New()
	var calls int
	a.SetOnChange(func() { calls++ })

	a.SetStatusForPreview(StatusNotInstalled, &Failure{Status: StatusNotInstalled})
	if calls == 0 {
		t.Fatal("onChange not called after status change")
	}
	if got := a.Status(); got != StatusNotInstalled {
		t.Fatalf("Status() = %v, want not_installed", got)
	}
	if a.Failure() == nil {
		t.Fatal("Failure() = nil, want set")
	}
}

// 未安装 Runtime 时 Connect 必须给出 not_installed 状态，而不是笼统失败。
func TestConnectReportsNotInstalled(t *testing.T) {
	// 不探测本机的真实 Runtime，包括 PATH 以外的常见安装位置。
	a := New()
	a.discoverRuntime = func() string { return "" }
	err := a.Connect(t.Context())
	if err == nil {
		t.Fatal("Connect() error = nil, want error")
	}
	if got := a.Status(); got != StatusNotInstalled {
		t.Fatalf("Status() = %v, want not_installed", got)
	}
}

// config.models_result 必须被 App 消费并缓存，供模型向导读取。
func TestHandleModelsResult(t *testing.T) {
	a := New()
	a.HandleModelsResult(protocol.ModelsResultParams{
		Provider: "openai",
		Models:   []string{"gpt-4.1", "gpt-4.1-mini"},
	})

	models, errMessage, ok := ModelsFor("openai")
	if !ok {
		t.Fatal("ModelsFor() ok = false, want true")
	}
	if errMessage != "" {
		t.Fatalf("ModelsFor() error = %q, want empty", errMessage)
	}
	if len(models) != 2 || models[0] != "gpt-4.1" {
		t.Fatalf("ModelsFor() = %v, want [gpt-4.1 gpt-4.1-mini]", models)
	}

	// 清除后不再可读，避免向导复用过期结果。
	ClearModelsFor("openai")
	if _, _, ok := ModelsFor("openai"); ok {
		t.Fatal("ModelsFor() ok = true after ClearModelsFor, want false")
	}
}

// 模型发现失败必须把错误透传，而不是返回空列表。
func TestHandleModelsResultError(t *testing.T) {
	a := New()
	a.HandleModelsResult(protocol.ModelsResultParams{
		Provider:     "custom",
		ErrorMessage: "unauthorized",
	})

	_, errMessage, ok := ModelsFor("custom")
	if !ok {
		t.Fatal("ModelsFor() ok = false, want true")
	}
	if errMessage != "unauthorized" {
		t.Fatalf("ModelsFor() error = %q, want unauthorized", errMessage)
	}
}

// 通知分发：timeline 与 session 未消费的才交给 App。
func TestHandleAppNotification(t *testing.T) {
	a := New()
	params, err := json.Marshal(protocol.ModelsResultParams{
		Provider: "anthropic",
		Models:   []string{"claude-sonnet-4"},
	})
	if err != nil {
		t.Fatal(err)
	}

	a.handleAppNotification(protocol.Notification{
		Method: protocol.NotifyConfigModelsResult,
		Params: params,
	})
	if models, _, ok := ModelsFor("anthropic"); !ok || len(models) != 1 {
		t.Fatalf("ModelsFor(anthropic) = %v ok=%v, want one model", models, ok)
	}

	// 其它通知必须被忽略，不能 panic 或误写缓存。
	a.handleAppNotification(protocol.Notification{
		Method: "agent.delta",
		Params: []byte(`{"content":"x"}`),
	})
}

// 关闭必须幂等，重复调用不能 panic。
func TestCloseIdempotent(t *testing.T) {
	a := New()
	if err := a.Close(); err != nil {
		t.Fatalf("Close() = %v, want nil", err)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("second Close() = %v, want nil", err)
	}
}

// Shutdown 未连接时也必须安全返回。
func TestShutdownWithoutConnection(t *testing.T) {
	a := New()
	a.Shutdown(t.Context())
}
