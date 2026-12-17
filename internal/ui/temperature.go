package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/alanchenchen/suna-app/internal/app"
)

// temperatureLimit 是协议允许的采样温度范围上限。
//
// Anthropic 只接受 0–1，但配置里可能出现跨服务商复用的值；这里按协议
// 的通用范围校验，具体上限仍由 Runtime 按协议拒绝。
const temperatureLimit = 2

// parseTemperature 解析用户填写的采样温度。
//
// 空输入表示「不配置」，映射为显式 null：编辑时清空已有值，创建时保持
// 未配置。返回的 ModelEdit 包装器区分「省略」与「清空」两种语义。
func parseTemperature(raw string) (app.NullableFloat, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return app.NullableFloat{}, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 || value > temperatureLimit {
		return app.NullableFloat{}, fmt.Errorf("temperature must be between 0 and %d", temperatureLimit)
	}
	return app.NullableFloat{Value: &value}, nil
}

// formatTemperature 把已保存的配置写回输入框；未配置时留空。
func formatTemperature(value *float64) string {
	if value == nil {
		return ""
	}
	return strconv.FormatFloat(*value, 'f', -1, 64)
}

// sameTemperatureInput 判断输入是否改变了配置。
//
// 两者都未配置时不发送字段，让编辑保持原有的「未设置」状态。
func sameTemperatureInput(input app.NullableFloat, saved *float64) bool {
	if input.Value == nil || saved == nil {
		return input.Value == nil && saved == nil
	}
	return *input.Value == *saved
}
