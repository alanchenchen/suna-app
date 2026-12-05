package timeline

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSafeIntentKeepsOneReadableLine(t *testing.T) {
	for _, tc := range []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"spaces", "   \t\n ", ""},
		{"plain", "查看项目结构", "查看项目结构"},
		{"collapse", "  Run   the\t\ntests  ", "Run the tests"},
		{"strip control", "Run\u0000the\u0007tests", "Runthetests"},
		{"strip direction override", "Run\u202etests", "Runtests"},
		{"keep unicode", "查一下有没有导出相关的新接口：", "查一下有没有导出相关的新接口："},
	} {
		if got := safeIntent(tc.in); got != tc.want {
			t.Errorf("%s: safeIntent(%q) = %q, want %q", tc.name, tc.in, got, tc.want)
		}
	}
}

func TestSafeIntentBoundsLength(t *testing.T) {
	long := strings.Repeat("笔", intentRunes+50)
	got := safeIntent(long)
	if !utf8.ValidString(got) {
		t.Fatal("intent is not valid UTF-8")
	}
	if n := utf8.RuneCountInString(got); n != intentRunes {
		t.Fatalf("intent runes = %d, want %d", n, intentRunes)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("truncated intent %q should end with an ellipsis", got)
	}
}

func TestSafeIntentRejectsInvalidUTF8(t *testing.T) {
	if got := safeIntent("Run\xFFtests"); got != "" {
		t.Fatalf("safeIntent(invalid UTF-8) = %q, want omission", got)
	}
}

func TestSafeGuardReasonBoundsLength(t *testing.T) {
	long := strings.Repeat("x", guardReasonRunes+20)
	got := safeGuardReason(long)
	if n := utf8.RuneCountInString(got); n != guardReasonRunes {
		t.Fatalf("reason runes = %d, want %d", n, guardReasonRunes)
	}
	// Runtime 只公布原因原文，没有稳定枚举：不能改写，只能原样截断。
	if got := safeGuardReason(`workspace boundary: exec.path "/x" resolves to "/y" outside workspace "/z"`); got !=
		`workspace boundary: exec.path "/x" resolves to "/y" outside workspace "/z"` {
		t.Fatalf("reason was rewritten: %q", got)
	}
}
