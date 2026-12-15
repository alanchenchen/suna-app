package ui

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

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
