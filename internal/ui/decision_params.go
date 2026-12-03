package ui

import (
	"encoding/json"
	"sort"
	"strings"
)

// sortedParamKeys 稳定排序审批参数，避免每次重绘顺序抖动。
func sortedParamKeys(params map[string]any) []string {
	keys := make([]string, 0, len(params))
	for key := range params {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// formatParamValue 把审批参数压成便于阅读的一行；复杂结构用 JSON，
// 但限制长度，不把整段输出铺满卡片。
func formatParamValue(value any) string {
	var text string
	switch v := value.(type) {
	case string:
		text = v
	case bool:
		if v {
			return "true"
		}
		return "false"
	case float64:
		text = strings.TrimSuffix(strings.TrimSuffix(formatFloat(v), "0"), ".")
	case nil:
		return ""
	default:
		encoded, err := json.Marshal(v)
		if err != nil {
			return ""
		}
		text = string(encoded)
	}
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		text = text[:200] + "…"
	}
	return text
}

func formatFloat(v float64) string {
	encoded, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(encoded)
}
