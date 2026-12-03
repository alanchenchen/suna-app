package app

import (
	"context"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// handleAppNotification 处理不属于 session / timeline 的通知。
//
// 目前只有 config.models_result：它只发给发起请求的连接，由 App 自己消费。
func (a *App) handleAppNotification(notification protocol.Notification) {
	switch notification.Method {
	case protocol.NotifyConfigModelsResult:
		var params protocol.ModelsResultParams
		if decodeJSON(notification.Params, &params) == nil {
			a.HandleModelsResult(params)
		}

	case protocol.NotifyConfigState:
		// 配置变更的权威推送：重建本地快照，避免设置页显示过期数据。
		var params protocol.ConfigParams
		if decodeJSON(notification.Params, &params) == nil {
			a.HandleConfigState(params)
		}

	case protocol.NotifyMemoryState:
		var params protocol.MemoryListResult
		if decodeJSON(notification.Params, &params) == nil {
			a.HandleMemoryState(params)
		}

	case protocol.NotifyMCPUpdated:
		var params protocol.MCPUpdatedParams
		if decodeJSON(notification.Params, &params) == nil {
			a.HandleMCPUpdated(params)
		}

	case protocol.NotifySkillLoad, protocol.NotifySkillReview:
		// Skill 生命周期只影响设置页的加载状态；
		// 收到后重拉列表，不解析具体阶段。
		go a.refreshSkills()
	}
}

// refreshSkills 重新拉取 Skill 列表。
//
// 用独立 context：通知回调不能阻塞读循环，且 Skill 列表不是关键路径。
func (a *App) refreshSkills() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = a.LoadSkills(ctx)
}

// decodeJSON 解码 JSON，失败返回错误供调用方忽略该条通知。
func decodeJSON(data []byte, out any) error {
	if len(data) == 0 {
		return nil
	}
	return jsonUnmarshal(data, out)
}
