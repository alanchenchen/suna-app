package timeline

import (
	"math"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
)

// ToolFeedback 只保留 agent.tool_end.metadata 中可展示的枚举、计数与任务标识。
// 计数为 nil 时未知，不等同于 0；结果正文、路径、命令和任意元数据不参与投影。
type ToolFeedback struct {
	Action, JobID, FileOperation string
	ExecStatus                   string
	ExecDurationMs               *int64
	MatchedFiles, Entries        *int64
	AddedLines, RemovedLines     *int64
	// EntryKind 是 fs_change 的目标类型：file / dir / missing。
	// 只在成功结果里有；失败时为空，不猜。
	EntryKind string
	// Recursive 与 Overwritten 只来自 Runtime 的显式字段。
	Recursive, Overwritten bool
	// HTTPStatus 与 BodyBytes 是 http 响应的结果摘要。
	HTTPStatus int
	BodyBytes  *int64
	// ImageName 是 read_image 实际加载到的图片名。
	//
	// attachment: 来源的参数里只有引用前缀，名字只在结果元数据里，
	// 不读它就只能在历史里显示成一行没有目标的“查看图片”。
	ImageName string
}

func projectToolFeedback(p protocol.ToolEndParams) ToolFeedback {
	var out ToolFeedback
	m := p.Metadata
	kind, _ := m["kind"].(string)
	action, _ := m["action"].(string)
	switch p.Tool {
	case "exec":
		if kind == "exec" {
			switch action {
			case "run", "status", "stop":
				out.Action = action
				// Duration is meaningful even on failed commands and partial stop errors.
				// Only accept v0.32.3 statuses and an exact, non-negative JSON integer
				// that can safely be converted to time.Duration in the UI.
				switch status, _ := m["exec_status"].(string); status {
				case "running", "exited", "stopped", "timed_out", "cancelled", "start_failed", "not_found", "access_denied":
					out.ExecStatus = status
					if n := observedCount(m["duration_ms"]); n != nil && *n <= math.MaxInt64/1_000_000 {
						out.ExecDurationMs = n
					}
				}
				if id, _ := m["job_id"].(string); !p.Error && isExecJobID(id) {
					out.JobID = id
				}
			}
		}
	case "read_image":
		if kind == "image_loaded" && !p.Error {
			out.ImageName = firstImageName(m["images"])
		}
	case "search":
		if kind == "search_result" && !p.Error {
			out.MatchedFiles = observedCount(m["files_matched"])
		}
	case "http":
		if kind == "http_response" {
			if status, ok := m["status"].(float64); ok && status >= 100 && status <= 599 {
				out.HTTPStatus = int(status)
			}
			out.BodyBytes = observedCount(m["body_bytes"])
		}
	case "filesystem":
		if !p.Error {
			switch {
			case kind == "fs_stat":
				out.Action = "stat"
			case kind == "fs_change":
				switch action {
				case "mkdir", "move", "copy", "remove":
					out.Action = action
					// entries 可能包含目录/链接；move 的 1 也不是递归总数。
					if action == "copy" || action == "remove" {
						out.Entries = observedCount(m["entries"])
					}
					// 文件与目录、是否递归是不同量级的操作，不能合并成一个「删除路径」。
					switch entryKind, _ := m["entry_kind"].(string); entryKind {
					case "file", "dir", "missing":
						out.EntryKind = entryKind
					}
					out.Recursive, _ = m["recursive"].(bool)
					out.Overwritten, _ = m["overwritten"].(bool)
				}
			}
		}
	case "editfile", "writefile":
		if kind == "file_change" && !p.Error {
			switch operation, _ := m["operation"].(string); operation {
			case "created", "appended", "updated", "unchanged":
				out.FileOperation = operation
			}
			out.AddedLines = observedCount(m["added_lines"])
			out.RemovedLines = observedCount(m["removed_lines"])
		}
	}
	return out
}

func observedCount(value any) *int64 { // 公共 JSON 解码使用 float64，只接受可精确表示的非负整数。
	n, ok := value.(float64)
	if !ok || n < 0 || n >= 1<<53 || math.Trunc(n) != n {
		return nil
	}
	count := int64(n)
	return &count
}

// firstImageName 只取第一张图片的展示名；来源与路径不参与投影。
func firstImageName(value any) string {
	images, ok := value.([]any)
	if !ok || len(images) == 0 {
		return ""
	}
	first, _ := images[0].(map[string]any)
	name, _ := first["name"].(string)
	return strings.TrimSpace(name)
}

func isExecJobID(s string) bool {
	// v0.32.3 使用 UUID；只回显成功结果的公开任务标识，不回显任意字符串。
	if len(s) != 36 {
		return false
	}
	for i := range len(s) {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if s[i] != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdef", rune(s[i])) {
			return false
		}
	}
	return true
}
