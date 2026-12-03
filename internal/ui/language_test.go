package ui

import (
	"testing"

	"github.com/alanchenchen/suna-app/locales"
)

// 系统语言标签必须归一到支持的语言。
func TestMatchLanguage(t *testing.T) {
	tests := []struct {
		tag  string
		want string
	}{
		{"zh-Hans", LangChinese},
		{"zh", LangChinese},
		{"zh-CN", LangChinese},
		{"zh-Hans-CN", LangChinese},
		{"zh-Hant", LangChinese},
		{"en", LangEnglish},
		{"en-US", LangEnglish},
		{"EN-gb", LangEnglish},
		{"ja", ""},
		{"de-DE", ""},
		{"", ""},
	}
	for _, tt := range tests {
		t.Run(tt.tag, func(t *testing.T) {
			if got := matchLanguage(tt.tag); got != tt.want {
				t.Fatalf("matchLanguage(%q) = %q, want %q", tt.tag, got, tt.want)
			}
		})
	}
}

// 语言的自称必须用该语言自己的写法，任何界面语言下都能认出。
func TestLanguageLabel(t *testing.T) {
	if got := languageLabel(LangChinese); got != "中文" {
		t.Fatalf("languageLabel(zh) = %q, want 中文", got)
	}
	if got := languageLabel(LangEnglish); got != "English" {
		t.Fatalf("languageLabel(en) = %q, want English", got)
	}
}

// 设置页必须列出所有支持的语言。
func TestLanguageOptions(t *testing.T) {
	options := languageOptions()
	if len(options) != len(supportedLanguages) {
		t.Fatalf("options = %d, want %d", len(options), len(supportedLanguages))
	}
	seen := map[string]bool{}
	for _, option := range options {
		if option.Tag == "" || option.Label == "" {
			t.Fatalf("incomplete option: %+v", option)
		}
		seen[option.Tag] = true
	}
	for _, tag := range supportedLanguages {
		if !seen[tag] {
			t.Fatalf("missing language %q in options", tag)
		}
	}
}

// 两个 catalog 必须覆盖同一组词条，否则切换语言会露出源语言。
func TestCatalogsInSync(t *testing.T) {
	en := locales.In(LangEnglish)
	zh := locales.In(LangChinese)

	// 用几个关键消息验证两个语言都有翻译且不同。
	pairs := []struct {
		name string
		en   string
		zh   string
	}{
		{"emptyPrompt", en.EmptyPrompt(), zh.EmptyPrompt()},
		{"actionSettings", en.ActionSettings(), zh.ActionSettings()},
		{"guardTitle", en.GuardTitle(), zh.GuardTitle()},
		{"statusConnecting", en.StatusConnecting(), zh.StatusConnecting()},
		{"settingsGeneral", en.SettingsGeneral(), zh.SettingsGeneral()},
	}
	for _, pair := range pairs {
		if pair.en == "" || pair.zh == "" {
			t.Fatalf("%s: empty translation (en=%q zh=%q)", pair.name, pair.en, pair.zh)
		}
		if pair.en == pair.zh {
			t.Fatalf("%s: en and zh are identical (%q)", pair.name, pair.en)
		}
	}
}

// 带占位符的消息必须正确插值。
func TestCatalogPlaceholders(t *testing.T) {
	en := locales.In(LangEnglish)
	got := en.ToolSteps("3", "readfile")
	if got == "" {
		t.Fatal("ToolSteps is empty")
	}
	// 插值后的文本必须包含两个参数。
	if !contains(got, "3") || !contains(got, "readfile") {
		t.Fatalf("ToolSteps = %q, want both arguments", got)
	}
}

// contains 报告 s 是否包含 sub。
func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
