package ui

import (
	"strings"

	"github.com/egoist/mygo"
)

// 支持的语言标签。
const (
	// LangChinese 是简体中文。
	LangChinese = "zh-Hans"
	// LangEnglish 是英文，也是源语言。
	LangEnglish = "en"
)

// supportedLanguages 是 App 提供的语言，顺序即设置页展示顺序。
var supportedLanguages = []string{LangChinese, LangEnglish}

// languageLabel 返回语言的自称，用于设置页展示。
//
// 用语言自己的写法（中文写"中文"、英文写"English"），
// 这样用户在任何界面语言下都能认出自己的语言。
func languageLabel(tag string) string {
	switch tag {
	case LangChinese:
		return "中文"
	case LangEnglish:
		return "English"
	}
	return tag
}

// detectLanguage 按系统偏好挑选支持的语言。
//
// MyGo 的 PreferredLanguages 按优先级返回用户的语言列表；
// 取第一个能匹配到支持语言的项。匹配时只看主语言标签，
// 所以 zh、zh-CN、zh-Hans-CN 都归到 zh-Hans。
func detectLanguage() string {
	for _, tag := range mygo.App.PreferredLanguages() {
		if matched := matchLanguage(tag); matched != "" {
			return matched
		}
	}
	return LangEnglish
}

// matchLanguage 把系统语言标签归一到支持的语言。
func matchLanguage(tag string) string {
	lower := strings.ToLower(strings.TrimSpace(tag))
	if lower == "" {
		return ""
	}
	// 中文：任何 zh 变体都归到简体（暂不区分繁体）。
	if strings.HasPrefix(lower, "zh") {
		return LangChinese
	}
	if strings.HasPrefix(lower, "en") {
		return LangEnglish
	}
	return ""
}

// applyLanguage 切换界面语言。
//
// 空字符串表示跟随系统：清除用户选择后重新按系统偏好决定。
func applyLanguage(tag string) {
	if tag == "" {
		mygo.App.SetLocale("")
		mygo.App.SetLocale(detectLanguage())
		return
	}
	mygo.App.SetLocale(tag)
}

// languageOptions 返回设置页可选的 (标签, 展示名) 列表。
func languageOptions() []struct {
	Tag   string
	Label string
} {
	options := make([]struct {
		Tag   string
		Label string
	}, 0, len(supportedLanguages))
	for _, tag := range supportedLanguages {
		options = append(options, struct {
			Tag   string
			Label string
		}{Tag: tag, Label: languageLabel(tag)})
	}
	return options
}

// InitLanguage 在应用就绪后初始化界面语言。
//
// 用户没有显式选择过时按系统偏好自动决定；选择过则保持用户的选择。
// MyGo 的 Locale() 已经处理了"跟随系统"的语义，这里只需在首次
// 启动时确保它落在受支持的语言上。
func InitLanguage() {
	current := mygo.App.Locale()
	if matchLanguage(current) != "" {
		return
	}
	mygo.App.SetLocale(detectLanguage())
}
