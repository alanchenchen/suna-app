package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestFormatTurnDuration(t *testing.T) {
	msg := locales.In("en")
	for _, tc := range []struct {
		duration time.Duration
		want     string
	}{
		{800 * time.Millisecond, msg.DurationMillis("800")},
		{59*time.Second + 900*time.Millisecond, msg.DurationSeconds("59.9")},
		{time.Minute, msg.DurationMinutes("1", "0")},
		{2*time.Minute + 8*time.Second, msg.DurationMinutes("2", "8")},
		{time.Hour, msg.DurationHours("1", "0")},
		{2*time.Hour + 8*time.Minute + 30*time.Second, msg.DurationHours("2", "8")},
	} {
		if got := formatElapsed(msg, tc.duration); got != tc.want {
			t.Errorf("formatElapsed(%v) = %q, want %q", tc.duration, got, tc.want)
		}
	}
}

func TestRenderTurnDurationIsLocalizedStaticText(t *testing.T) {
	entry := &timeline.Entry{ID: "elapsed", Kind: timeline.KindTurnDuration, TurnDuration: time.Minute + 23*time.Second}
	tester := myui.NewTester(func(c *myui.Context) { renderTurnDuration(c, LightTheme(), entry) }, 320, 80)
	tester.SetLocale("en")
	want := locales.TurnWorkedFor(locales.In("en").DurationMinutes("1", "23"))
	if node, ok := tester.AccessByRole(myui.RoleText, want); !ok || node.Focusable {
		t.Fatalf("marker is not static accessible text: %+v (found %v)", node, ok)
	}
	en, zh := locales.In(LangEnglish), locales.In(LangChinese)
	if enLabel, zhLabel := en.TurnWorkedFor(en.DurationMinutes("1", "23")), zh.TurnWorkedFor(zh.DurationMinutes("1", "23")); enLabel == "" || zhLabel == "" || enLabel == zhLabel {
		t.Fatalf("missing localized labels: en=%q zh=%q", enLabel, zhLabel)
	}
}
