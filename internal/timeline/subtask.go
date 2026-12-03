package timeline

import "strings"

// spawnToolName 是 Runtime 委派子任务的工具名。
const spawnToolName = "spawn"

// subtaskIDPrefix 是 spawn 子工具 tool_call_id 的前缀。
//
// Runtime 目前用 "spawn:<spawnID>:<childID>" 表示子任务内部的工具调用
// （internal/agent/tools.go），但该约定尚未写入 docs/protocol.md。
// 这里集中解析，其余代码只消费 parent/child 两个字段；协议新增结构化的
// parent_tool_call_id 后，删除本文件即可。
const subtaskIDPrefix = "spawn:"

// parseSubtaskID 拆分 spawn 子工具 ID，返回父 spawn ID 与子调用 ID。
// 非子任务 ID 返回空 parent 与原 ID。
func parseSubtaskID(id string) (parent, child string) {
	if !strings.HasPrefix(id, subtaskIDPrefix) {
		return "", id
	}
	rest := strings.TrimPrefix(id, subtaskIDPrefix)
	parent, child, ok := strings.Cut(rest, ":")
	if !ok || parent == "" || child == "" {
		return "", id
	}
	return parent, child
}

// IsSubtaskRoot 报告条目是否为一次 spawn 调用本身。
func IsSubtaskRoot(entry *Entry) bool {
	return entry != nil && entry.Kind == KindTool && entry.Tool == spawnToolName && entry.SubtaskParent == ""
}

// Children 返回某个 spawn 条目下的子工具行，顺序与事件顺序一致。
func (t *Timeline) Children(parentID string) []*Entry {
	if parentID == "" {
		return nil
	}
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]*Entry, 0, 4)
	for _, entry := range t.entries {
		if entry.SubtaskParent == parentID {
			out = append(out, entry)
		}
	}
	return out
}

// Subtasks 返回时间线上的所有 spawn 条目。
func (t *Timeline) Subtasks() []*Entry {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := make([]*Entry, 0, 2)
	for _, entry := range t.entries {
		if IsSubtaskRoot(entry) {
			out = append(out, entry)
		}
	}
	return out
}
