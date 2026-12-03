package ui

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// 只识别首个普通词中的已知执行程序，不解析 shell、不寻找包装器后的程序，
// 也不回显路径、参数、环境变量或命令中的其它词。
func safeCommandExecutable(command string) string {
	const maxPrefix = 65 // 最多读取 64 字节的候选词和一个分隔符。
	complete := len(command) <= maxPrefix
	command = strings.TrimLeft(command[:min(len(command), maxPrefix)], " \t")
	if i := strings.IndexAny(command, " \t"); i >= 0 {
		command = command[:i]
	} else if !complete || len(command) == maxPrefix {
		return ""
	}
	// 只识别常见系统前缀，不把任意路径的叶名误当作已知程序。
	for _, prefix := range []string{"/usr/bin/", "/bin/", "/usr/local/bin/", "/opt/homebrew/bin/"} {
		if rest, ok := strings.CutPrefix(command, prefix); ok {
			command = rest
			break
		}
	}
	if strings.IndexFunc(command, func(r rune) bool { return r > unicode.MaxASCII }) >= 0 {
		return ""
	}
	if name := strings.ToLower(command); strings.HasSuffix(name, ".exe") {
		// Windows 的裸执行文件名；仍须命中同一份白名单。
		command = strings.TrimSuffix(name, ".exe")
	}
	switch command {
	case "git", "go", "python", "python3", "node", "npm", "pnpm", "yarn", "cargo", "make",
		"ls", "pwd", "find", "cat", "head", "tail", "wc", "grep", "rg", "sed", "awk", "echo", "printf",
		"curl", "wget", "tar", "zip", "unzip", "docker", "kubectl", "ffmpeg", "magick", "jq":
		return command
	}
	return ""
}

func processMCPNames(id string) (server, tool string, ok bool) {
	name, prefix := strings.CutPrefix(id, "mcp__")
	server, tool, separated := strings.Cut(name, "__")
	return server, tool, prefix && separated && validMCPName(server) && validMCPName(tool)
}

func validMCPName(name string) bool {
	if len(name) == 0 || len(name) > 48 || !processASCIILetter(name[0]) ||
		strings.Contains(name, "__") || strings.HasSuffix(name, "_") || strings.HasSuffix(name, "-") || sensitiveProcessName(name) {
		return false
	}
	return strings.IndexFunc(name, func(r rune) bool {
		return r > unicode.MaxASCII || !(processASCIILetter(byte(r)) || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) == -1 && !opaqueProcessText(name)
}

func processASCIILetter(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func humanMCPName(name string) string {
	var label strings.Builder
	for i := range len(name) {
		b := name[i]
		if b == '-' || b == '_' {
			label.WriteByte(' ')
			continue
		}
		// 分隔常见的 camelCase，同时保留首字母缩写。
		if i > 0 && b >= 'A' && b <= 'Z' {
			prev := name[i-1]
			if prev >= 'a' && prev <= 'z' ||
				prev >= 'A' && prev <= 'Z' && i+1 < len(name) && name[i+1] >= 'a' && name[i+1] <= 'z' {
				label.WriteByte(' ')
			}
		}
		if i == 0 && b >= 'a' && b <= 'z' {
			b -= 'a' - 'A'
		}
		label.WriteByte(b)
	}
	return strings.Join(strings.Fields(label.String()), " ")
}

const processTaskDescriptionRunes = 360

// 只预览 spawn 的 task 字段；允许普通段落和列表。遇到疑似嵌入上下文、凭据、路径
// 或非自然语言时停止，不跳过后继续回显。此规则不是通用的秘密检测器。
func subtaskDescription(value any) string {
	text, ok := value.(string)
	if !ok || len(text) > 8*1024 || !utf8.ValidString(text) {
		return ""
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if sensitiveSubtaskText(strings.Join(strings.Fields(text), " ")) {
		return ""
	}
	const maxLines = 8
	lines := make([]string, 0, maxLines)
	omitted, blank := false, false
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Trim(line, " \t") == "" {
			blank = true
			continue
		}
		line, ok := subtaskTaskLine(line)
		if !ok || len(lines) >= maxLines {
			omitted = true
			break
		}
		if blank && len(lines) > 0 {
			if len(lines) == maxLines-1 {
				omitted = true
				break
			}
			lines = append(lines, "")
		}
		blank = false
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return ""
	}
	text = strings.Join(lines, "\n")
	limit := processTaskDescriptionRunes
	if omitted {
		limit-- // 给省略号留出空间。
	}
	if utf8.RuneCountInString(text) > limit {
		for i := range text {
			if limit == 1 {
				return strings.TrimSpace(text[:i]) + "…"
			}
			limit--
		}
	}
	if omitted {
		return text + "…"
	}
	return text
}

func subtaskTaskLine(line string) (string, bool) {
	// 拒绝控制字符（包括非 CRLF 的 CR）和双向文本标记；只将 tab 和普通空格折叠。
	if strings.ContainsFunc(line, func(r rune) bool { return unicode.IsControl(r) && r != '\t' || unicode.Is(unicode.Cf, r) }) {
		return "", false
	}
	line = strings.Join(strings.Fields(strings.Trim(line, " \t")), " ")
	// 接受常见的列表标记，但不解析 Markdown 或回显其它标记。
	for _, bullet := range []string{"* ", "+ ", "• "} {
		if rest, ok := strings.CutPrefix(line, bullet); ok {
			line = "- " + rest
			break
		}
	}
	label, _, _ := strings.Cut(strings.TrimLeft(strings.ToLower(line), "- "), ":")
	label, _, _ = strings.Cut(label, "：")
	switch strings.TrimSpace(label) {
	case "context", "background", "private context", "additional context", "extra context", "上下文", "背景", "补充上下文":
		return "", false
	}
	hasLetter := false
	for _, r := range line {
		switch {
		case unicode.IsLetter(r):
			hasLetter = true
		case unicode.IsMark(r), unicode.IsNumber(r),
			strings.ContainsRune(" .,:!?;()'\"’‘“”–—-，。：！？；（）、「」『』", r):
		default:
			return "", false
		}
	}
	if !hasLetter || opaqueProcessText(line) {
		return "", false
	}
	for _, word := range strings.Fields(line) {
		// 不回显裸域名、文件名或带冒号的无空格标识符。
		word = strings.Trim(word, "()'\"’‘“”.,!?;:，。！？；：（）、")
		if strings.ContainsAny(word, ".:") {
			return "", false
		}
	}
	return line, true
}

func sensitiveSubtaskText(text string) bool {
	if sensitiveProcessName(text) {
		return true
	}
	lower := strings.ToLower(text)
	for _, hint := range []string{"authorization", "bearer", "cookie", "passphrase", "access key", "api key", "private key", "access code", "pin code", "client key", "密码", "密钥", "凭据", "令牌", "验证码"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	for _, word := range strings.FieldsFunc(lower, func(r rune) bool {
		return r > unicode.MaxASCII || !(processASCIILetter(byte(r)) || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) {
		if strings.HasPrefix(word, "sk-") {
			return true
		}
	}
	return false
}

// v0.32.3 的 spawn.model 是所明确选择的 provider/model；模型 ID 本身可以有命名空间，
// 服务商名也可以是可读的 Unicode。这里只接受可安全展示的子集，不从其它字段推测。
func subtaskModelRef(value any) string {
	ref, ok := value.(string)
	if !ok || ref == "" || len(ref) > 180 || !utf8.ValidString(ref) || sensitiveSubtaskText(ref) {
		return ""
	}
	provider, model, ok := strings.Cut(ref, "/")
	if !ok || utf8.RuneCountInString(provider) > 48 || !validSubtaskModelPart(provider, true) || opaqueProcessText(provider) {
		return ""
	}
	if strings.Count(model, "/") > 2 {
		return ""
	}
	for part := range strings.SplitSeq(model, "/") {
		if len(part) > 96 || !validSubtaskModelPart(part, false) {
			return ""
		}
		for word := range strings.FieldsFuncSeq(part, func(r rune) bool { return r == '.' || r == '-' || r == '_' }) {
			// 模型版本常用 YYYYMMDD；其余不透明片段仍不回显。
			if opaqueProcessText(word) {
				if len(word) != 8 {
					return ""
				}
				if _, err := time.Parse("20060102", word); err != nil {
					return ""
				}
			}
		}
	}
	return ref
}

func validSubtaskModelPart(part string, provider bool) bool {
	letterOrNumber := func(r rune) bool {
		return (provider || r <= unicode.MaxASCII) && (unicode.IsLetter(r) || unicode.IsNumber(r))
	}
	first, _ := utf8.DecodeRuneInString(part)
	last, _ := utf8.DecodeLastRuneInString(part)
	if !letterOrNumber(first) || !letterOrNumber(last) || strings.Contains(part, "..") {
		return false
	}
	return !strings.ContainsFunc(part, func(r rune) bool {
		return !letterOrNumber(r) && !strings.ContainsRune(".-_", r) && !(provider && strings.ContainsRune(" –—", r))
	})
}

// 排除长的不透明 ASCII 片段、常见编号和散列。该检查不是通用的秘密检测器。
func opaqueProcessText(text string) bool {
	run, digits := 0, 0
	for i := range len(text) {
		b := text[i]
		if b >= '0' && b <= '9' {
			digits++
			run++
		} else if processASCIILetter(b) {
			run++
		} else {
			run, digits = 0, 0
		}
		if run > 24 || digits >= 6 {
			return true
		}
	}
	return false
}
