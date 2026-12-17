package ui

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

func toolOperation(locale string, tool *timeline.Entry) string {
	msg := locales.In(locale)
	p := tool.ToolParams
	switch tool.Tool {
	case "exec":
		switch execOperation(tool) {
		case "status":
			return msg.ProcessCheckJob()
		case "stop":
			return msg.ProcessStopJob()
		case "background":
			return msg.ProcessBackgroundCommand()
		case "run":
			return msg.ProcessRunCommand()
		}
	case "readfile":
		return msg.ProcessReadFile()
	case "read_image":
		return msg.ProcessReadImage()
	case "listdir":
		return msg.ProcessListFolder()
	case "writefile", "editfile":
		switch tool.ToolFeedback.FileOperation {
		case "created":
			return msg.ProcessCreateFile()
		case "appended":
			return msg.ProcessAppendFile()
		case "unchanged":
			return msg.ProcessFileUnchanged()
		}
		if tool.Tool == "editfile" {
			return msg.ProcessEditFile()
		}
		mode, _ := p["mode"].(string)
		if tool.ToolFeedback.FileOperation == "" {
			// 无结果时仅描述请求的写入方式，不推断默认写入是否创建了文件。
			switch mode {
			case "create_new":
				return msg.ProcessCreateFile()
			case "append":
				return msg.ProcessAppendFile()
			}
		}
		return msg.ProcessWriteFile()
	case "filesystem":
		return filesystemOperation(msg, tool)
	case "http":
		// HTTP 默认 GET；方法为稳定枚举，不回显 URL 或 headers/body。
		method, valid := p["method"].(string)
		method = strings.ToUpper(strings.TrimSpace(method))
		if _, present := p["method"]; p != nil && method == "" && (!present || valid) {
			method = "GET"
		}
		switch method {
		case "GET", "HEAD", "POST", "PUT", "PATCH", "DELETE":
			return msg.ProcessNetwork() + " · " + method
		}
	case "skill_start":
		return msg.ProcessSkillStart()
	case "askuser":
		// 提问不是“其他工具”：它在流程里是一个明确的动作。
		return msg.ProcessAskUser()
	}
	if server, name, ok := processMCPNames(tool.Tool); ok {
		return humanMCPName(name) + " (" + humanMCPName(server) + ")"
	}
	return toolCategory(tool.Tool).label(locale)
}

// filesystemOperation 按 Runtime 报告的目标类型区分文件与目录。
//
// 删除一个文件、删除空目录、递归删除整个目录是不同量级的操作，
// 不能都叫「删除路径」。没有 entry_kind 时退回原本文案，不猜。
func filesystemOperation(msg locales.Messages, tool *timeline.Entry) string {
	action := filesystemAction(tool)
	kind, recursive := tool.ToolFeedback.EntryKind, tool.ToolFeedback.Recursive
	switch action {
	case "stat":
		return msg.ProcessInspectPath()
	case "mkdir":
		return msg.ProcessCreateFolder()
	case "move":
		if kind == "dir" {
			return msg.ProcessMoveFolder()
		}
		if kind == "file" {
			return msg.ProcessMoveFile()
		}
		return msg.ProcessMovePath()
	case "copy":
		if kind == "dir" && recursive {
			return msg.ProcessCopyFolderRecursive()
		}
		if kind == "dir" {
			return msg.ProcessCopyFolder()
		}
		if kind == "file" {
			return msg.ProcessCopyFile()
		}
		return msg.ProcessCopyPath()
	case "remove":
		if kind == "missing" {
			return msg.ProcessRemoveMissing()
		}
		if kind == "dir" && recursive {
			return msg.ProcessRemoveFolderRecursive()
		}
		if kind == "dir" {
			return msg.ProcessRemoveFolder()
		}
		if kind == "file" {
			return msg.ProcessRemoveFile()
		}
		return msg.ProcessRemovePath()
	}
	return msg.ProcessOther()
}

// execOperation 区分同一个 exec 工具的不同动作，避免把轮询或停止算成执行命令。
func execOperation(tool *timeline.Entry) string {
	p := tool.ToolParams
	action := tool.ToolFeedback.Action
	if p != nil {
		if param, present := p["action"]; present {
			action, _ = param.(string)
			if action == "background" { // 不是公开的 wire action。
				return ""
			}
		} else {
			action = "run"
		}
	}
	if action == "run" {
		if background, _ := p["background"].(bool); background || (p == nil && tool.ToolFeedback.JobID != "") {
			return "background"
		}
	}
	return action
}

func filesystemAction(tool *timeline.Entry) string {
	if tool.ToolFeedback.Action != "" {
		return tool.ToolFeedback.Action
	}
	action, _ := tool.ToolParams["action"].(string)
	return action
}

// 常规历史只展示明确的目标，不回显命令参数或结果。
func toolTarget(tool *timeline.Entry) string {
	p := tool.ToolParams
	path, _ := p["path"].(string)
	switch tool.Tool {
	case "readfile", "listdir", "writefile", "editfile":
		return localTargetName(path)
	case "search":
		// 搜索的关键是搜了什么：只给路径时每一行都一样。
		if label := searchPatternLabel(tool); label != "" {
			return label
		}
		return localTargetName(path)
	case "read_image":
		source, _ := p["source"].(string)
		if name := imageSourceLabel(source); name != "" {
			return name
		}
		// attachment: 来源没有可展示的位置，名字只能来自结果元数据。
		return tool.ToolFeedback.ImageName
	case "skill_start":
		// 验证哪个技能：name 是唯一能区分两行的信息。
		if name, _ := p["name"].(string); strings.TrimSpace(name) != "" {
			return strings.TrimSpace(name)
		}
		return ""
	case "filesystem":
		source := localTargetName(path)
		if action := filesystemAction(tool); action == "move" || action == "copy" {
			dest, _ := p["destination"].(string)
			target := localTargetName(dest)
			switch {
			case source != "" && target != "" && source != target:
				return source + " → " + target
			case source != "" && target != "":
				// 同名时写目标目录，否则 a → a 什么也没说。
				return source + " → " + localTargetName(parentDir(dest)) + "/"
			case target != "":
				return "… → " + target
			case source != "":
				return source + " → …"
			}
		}
		return source
	}
	return ""
}

// searchPatternLabel 返回搜索词，优先单模式，其次备选词。
func searchPatternLabel(tool *timeline.Entry) string {
	if pattern, _ := tool.ToolParams["pattern"].(string); strings.TrimSpace(pattern) != "" {
		return "\"" + strings.TrimSpace(pattern) + "\""
	}
	if terms, ok := tool.ToolParams["terms"].([]any); ok {
		for _, term := range terms {
			if text, _ := term.(string); strings.TrimSpace(text) != "" {
				return "\"" + strings.TrimSpace(text) + "\""
			}
		}
	}
	return ""
}

// imageSourceLabel 把图片来源缩成一行：本地取叶子名，URL 取主机名。
//
// attachment: 是会话附件目录里的名字，不是路径，没有可展示的位置。
func imageSourceLabel(source string) string {
	source = strings.TrimSpace(source)
	if strings.HasPrefix(source, "attachment:") {
		return ""
	}
	if u, err := url.Parse(source); err == nil && u.Host != "" {
		return u.Host
	}
	return localTargetName(source)
}

// parentDir 去掉最后一段，只用于展示。
func parentDir(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	p = strings.TrimRight(p, "/")
	if i := strings.LastIndexByte(p, '/'); i > 0 {
		return p[:i]
	}
	return ""
}

// localTargetName 只保留路径的最后一段。
//
// 不在这里做敏感名或隐藏目录判断：这些路径都是模型实际操作的，
// 遮掉只会让用户看不清发生了什么。只排除无法当路径展示的输入。
func localTargetName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	if strings.Contains(p, "://") {
		return ""
	}
	if strings.ContainsFunc(p, unicode.IsControl) {
		return ""
	}
	p = strings.TrimRight(p, "/")
	name := p[strings.LastIndexByte(p, '/')+1:]
	if name == "" || name == "." || name == ".." {
		return ""
	}
	return name
}

func sensitiveProcessName(name string) bool {
	name = strings.ToLower(name)
	for _, hint := range []string{"credential", "password", "passwd", "secret", "token", "api_key", "api-key", "apikey", "private_key", "private-key", "id_ed25519", "id_ecdsa", "id_rsa"} {
		if strings.Contains(name, hint) {
			return true
		}
	}
	for _, ext := range []string{".pem", ".key", ".p12", ".pfx"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

func safeSkillName(name string) string {
	if safeProcessName(name, false) && !strings.HasPrefix(name, ".") && !sensitiveProcessName(name) {
		return name
	}
	return ""
}

func safeProcessName(name string, spaces bool) bool {
	if name == "" || len(name) > 320 || utf8.RuneCountInString(name) > 80 || strings.TrimSpace(name) != name {
		return false
	}
	return !strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '.' && r != '-' && r != '_' && !(spaces && r == ' ')
	})
}
