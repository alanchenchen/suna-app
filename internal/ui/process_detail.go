package ui

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

// toolDetailField 是展开后的一行「标签 —— 值」。
type toolDetailField struct {
	label, value string
	mono         bool
}

// toolDetailFields 返回一个工具展开后的详细字段。
//
// 主行只放能区分这一行的最少信息，其余都在这里：单工具最多三行，
// 分组里每个工具一行。没有可展示的参数时给一句话，让展开行为一致。
func toolDetailFields(msg locales.Messages, tool *timeline.Entry) []toolDetailField {
	var out []toolDetailField
	add := func(label, value string, mono bool) {
		if strings.TrimSpace(value) != "" {
			out = append(out, toolDetailField{label: label, value: value, mono: mono})
		}
	}
	p := tool.ToolParams
	str := func(key string) string {
		value, _ := p[key].(string)
		return strings.TrimSpace(value)
	}

	switch tool.Tool {
	case "readfile":
		add(msg.ProcessDetailPath(), str("path"), true)
		add(msg.ProcessDetailRange(), readRangeLabel(msg, tool), false)
	case "exec":
		// 后台与轮询没有命令可展，只给任务 id。带命令的走 showToolCommand。
		if tool.ToolFeedback.JobID != "" {
			out = append(out, toolDetailField{value: msg.ProcessJobID(tool.ToolFeedback.JobID), mono: true})
		}
		return out
	case "listdir":
		add(msg.ProcessDetailPath(), str("path"), true)
		add(msg.ProcessDetailRange(), listScopeLabel(msg, tool), false)
	case "writefile":
		add(msg.ProcessDetailPath(), str("path"), true)
		add(msg.ProcessDetailMode(), writeModeLabel(msg, tool), false)
	case "editfile":
		add(msg.ProcessDetailPath(), str("path"), true)
		if n := editCount(tool); n > 0 {
			add(msg.ProcessDetailRange(), msg.ProcessDetailReplacements(strconv.Itoa(n)), false)
		}
	case "read_image":
		if source := str("source"); !strings.HasPrefix(source, "attachment:") {
			add(msg.ProcessDetailSource(), source, true)
		}
	case "search":
		add(msg.ProcessDetailPath(), str("path"), true)
		add(msg.ProcessDetailMode(), searchModeLabel(msg, tool), false)
	case "http":
		add(msg.ProcessDetailURL(), str("url"), true)
		if method := str("method"); method != "" {
			add(msg.ProcessDetailMode(), strings.ToUpper(method), false)
		}
	case "filesystem":
		add(msg.ProcessDetailSource(), str("path"), true)
		if action := filesystemAction(tool); action == "move" || action == "copy" {
			add(msg.ProcessDetailTarget(), str("destination"), true)
		}
		add(msg.ProcessDetailFlags(), filesystemFlags(msg, tool, p), false)
	case "skill_load":
		add(msg.ProcessDetailSource(), str("path"), true)
		if scope := str("scope"); scope != "" {
			add(msg.ProcessDetailScope(), scope, false)
		}
	case "skill_start":
		add(msg.ProcessDetailSource(), str("source"), true)
		if action := str("action"); action != "" {
			add(msg.ProcessDetailMode(), action, false)
		}
	default:
		if strings.HasPrefix(tool.Tool, "mcp__") {
			add(msg.ProcessDetailParams(), compactParams(p), true)
		}
	}
	if len(out) == 0 {
		// 没有任何可展示的参数就不做成可展开：
		// 点开只看到一句“无更多信息”是假交互。
		return nil
	}
	return out
}

func readRangeLabel(msg locales.Messages, tool *timeline.Entry) string {
	intParam := func(key string) int {
		switch v := tool.ToolParams[key].(type) {
		case float64:
			return int(v)
		case int:
			return v
		}
		return 0
	}
	start, count, tail := intParam("start_line"), intParam("line_count"), intParam("tail_lines")
	switch {
	case tail > 0:
		return msg.ProcessDetailLines("…", strconv.Itoa(tail))
	case start > 0 && count > 0:
		return msg.ProcessDetailLines(strconv.Itoa(start), strconv.Itoa(start+count-1))
	case start > 0:
		return msg.ProcessDetailLines(strconv.Itoa(start), "…")
	}
	return msg.ProcessDetailAll()
}

func listScopeLabel(msg locales.Messages, tool *timeline.Entry) string {
	parts := []string{}
	if recursive, _ := tool.ToolParams["recursive"].(bool); recursive {
		depth := 3
		if v, ok := tool.ToolParams["max_depth"].(float64); ok && v > 0 {
			depth = int(v)
		}
		parts = append(parts, msg.ProcessDetailRecursiveDepth(strconv.Itoa(depth)))
	} else {
		parts = append(parts, msg.ProcessDetailAll())
	}
	if n := tool.ToolFeedback.Entries; n != nil {
		parts = append(parts, msg.ProcessDetailItems(strconv.FormatInt(*n, 10)))
	}
	return strings.Join(parts, " · ")
}

func writeModeLabel(msg locales.Messages, tool *timeline.Entry) string {
	switch tool.ToolFeedback.FileOperation {
	case "created":
		return msg.ProcessDetailCreateMode()
	case "appended":
		return msg.ProcessDetailAppendMode()
	case "unchanged":
		return msg.ProcessFileUnchanged()
	}
	if mode, _ := tool.ToolParams["mode"].(string); mode == "create_new" {
		return msg.ProcessDetailCreateMode()
	} else if mode == "append" {
		return msg.ProcessDetailAppendMode()
	}
	return msg.ProcessDetailWriteMode()
}

func editCount(tool *timeline.Entry) int {
	edits, ok := tool.ToolParams["edits"].([]any)
	if !ok {
		return 0
	}
	return len(edits)
}

func searchModeLabel(msg locales.Messages, tool *timeline.Entry) string {
	mode, _ := tool.ToolParams["mode"].(string)
	if mode == "" {
		mode = "auto"
	}
	scope, _ := tool.ToolParams["scope"].(string)
	if scope == "" {
		scope = "workspace"
	}
	return mode + " · " + scope
}

func filesystemFlags(msg locales.Messages, tool *timeline.Entry, p map[string]any) string {
	flags := []string{}
	if recursive, _ := p["recursive"].(bool); recursive || tool.ToolFeedback.Recursive {
		flags = append(flags, msg.ProcessDetailRecursiveFlag())
	}
	if overwrite, _ := p["overwrite"].(bool); overwrite || tool.ToolFeedback.Overwritten {
		flags = append(flags, msg.ProcessDetailOverwriteFlag())
	}
	if n := tool.ToolFeedback.Entries; n != nil {
		flags = append(flags, msg.ProcessDetailItems(strconv.FormatInt(*n, 10)))
	}
	return strings.Join(flags, " · ")
}

// compactParams 把 MCP 参数压成一行 JSON。
//
// MCP 工具没有统一 schema，只能原样给出参数；定长截断避免一行撑满视口。
func compactParams(p map[string]any) string {
	if len(p) == 0 {
		return ""
	}
	raw, err := json.Marshal(p)
	if err != nil {
		return ""
	}
	text := string(raw)
	if len([]rune(text)) > 240 {
		runes := []rune(text)
		return string(runes[:240]) + "…"
	}
	return text
}
