package ui

import (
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

// applyLanguage 切换界面语言。
//
// 跟随系统就是清掉用户选择：MyGo 的 Locale() 自己按系统偏好解析，
// 不需要 App 再猜一遍。
func applyLanguage(tag string) {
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
