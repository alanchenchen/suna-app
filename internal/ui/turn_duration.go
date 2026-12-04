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
	// 总耗时保留一位小数，与运行中的 formatDuration 一致；不显示毫秒。
	seconds := duration.Seconds()
	switch {
	case seconds < 1:
		return locales.DurationSeconds("<1")
	case seconds < 60:
		return locales.DurationSeconds(strconv.FormatFloat(seconds, 'f', 1, 64))
	case seconds < 3600:
		return locales.DurationMinutes(strconv.Itoa(int(seconds)/60), strconv.Itoa(int(seconds)%60))
	default:
		return locales.DurationHours(strconv.Itoa(int(seconds)/3600), strconv.Itoa(int(seconds)/60%60))
	}
}
