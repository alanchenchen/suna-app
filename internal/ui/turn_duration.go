package ui

import (
	"strconv"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func renderTurnDuration(c *ui.Context, theme Theme, e *timeline.Entry) {
	ui.Row(c).Key(e.ID).FillWidth().Padding(0, 0, messageGap, 0).Children(func() {
		ui.Text(c, locales.TurnWorkedFor(formatTurnDuration(e.TurnDuration))).
			FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	})
}

func formatTurnDuration(duration time.Duration) string {
	// 总耗时用整秒或更粗的单位，不显示毫秒，也不把不到一秒说成零秒。
	seconds := int(duration / time.Second)
	switch {
	case seconds < 1:
		return locales.DurationSeconds("<1")
	case seconds < 60:
		return locales.DurationSeconds(strconv.Itoa(seconds))
	case seconds < 3600:
		return locales.DurationMinutes(strconv.Itoa(seconds/60), strconv.Itoa(seconds%60))
	default:
		return locales.DurationHours(strconv.Itoa(seconds/3600), strconv.Itoa(seconds/60%60))
	}
}
