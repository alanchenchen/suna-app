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
		ui.Text(c, locales.TurnWorkedFor(formatElapsed(locales.In(c.Locale()), e.TurnDuration))).
			FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	})
}

// formatElapsed 是 App 里唯一的时长写法，并随界面语言变化。
//
// 全 App 只有这一套单位：毫秒、秒、分秒、时分。工具耗时、思考耗时、
// 本轮用时、压缩等待都用它，避免同一个界面里出现 "3.2s" 和 "3.2 秒" 两种写法。
func formatElapsed(msg locales.Messages, elapsed time.Duration) string {
	if elapsed < 0 {
		elapsed = 0
	}
	switch {
	case elapsed < time.Millisecond:
		return msg.DurationMillis("<1")
	case elapsed < time.Second:
		return msg.DurationMillis(strconv.FormatInt(int64(elapsed/time.Millisecond), 10))
	case elapsed < time.Minute:
		return msg.DurationSeconds(strconv.FormatFloat(elapsed.Seconds(), 'f', 1, 64))
	case elapsed < time.Hour:
		return msg.DurationMinutes(strconv.Itoa(int(elapsed.Minutes())), strconv.Itoa(int(elapsed.Seconds())%60))
	default:
		return msg.DurationHours(strconv.Itoa(int(elapsed.Hours())), strconv.Itoa(int(elapsed.Minutes())%60))
	}
}

// renderTurnDurationInline 在本轮最后一行里显示用时。
//
// 与 renderTurnDuration 的区别：不占整行、不带底部间距，
// 由调用方决定它和复制按钮怎么排。
func renderTurnDurationInline(c *ui.Context, theme Theme, e *timeline.Entry) {
	ui.Text(c, locales.TurnWorkedFor(formatElapsed(locales.In(c.Locale()), e.TurnDuration))).
		FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).Grow(1).MinWidth(0)
}
