package ui

import (
	"fmt"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

const (
	processGap                = 3
	processIndent             = 19
	processReasoningMaxHeight = 240
)

type processHeading struct {
	title   string
	state   string
	elapsed string
	delta   []string
}

func (h processHeading) label() string {
	label := h.title
	if len(h.delta) > 0 {
		label += " · " + strings.Join(h.delta, " ")
	}
	if h.state != "" {
		label += " · " + h.state
	}
	if h.elapsed != "" {
		label += " · " + h.elapsed
	}
	return label
}

// processRow 没有额外信息时绘制普通行，不渲染空箭头或可聚焦控件。
func (v *TimelineView) processRow(c *ui.Context, theme Theme, id string, category processCategory, heading processHeading, ink color.NRGBA, details func()) {
	ui.Column(c).Key(id).FillWidth().Padding(0, 0, processGap, 0).Gap(4).
		Transition(enterTransition()).Children(func() {
		if details == nil {
			processHeadingRow(c, theme, category, heading, ink, false, nil)
			return
		}
		expanded := v.expanded[id]
		trigger := processHeadingRow(c, theme, category, heading, ink, expanded, func() {
			if expanded {
				delete(v.expanded, id)
			} else {
				v.expanded[id] = true
			}
		})
		if expanded {
			panel := ui.Column(c).FillWidth().Padding(0, 0, 4, processIndent).Gap(4)
			panel.Children(details)
			trigger.Controls(panel)
		}
	})
}

func processHeadingRow(c *ui.Context, theme Theme, category processCategory, heading processHeading, ink color.NRGBA, expanded bool, toggle func()) ui.Element {
	var row ui.Element
	if toggle == nil {
		row = ui.Row(c)
	} else {
		row = ui.ButtonBase(c).Role(ui.RoleDisclosure).Label(heading.label()).Expanded(expanded).Radius(5).Cursor(ui.CursorPointer).OnClick(toggle)
		if row.Hovered() || row.Focused() {
			row.Background(nrgba(theme.Surface))
		}
	}
	row.AlignSelf(ui.Start).MaxWidthPercent(100).Justify(ui.Start).AlignItems(ui.Center).Gap(7).Padding(2, 4, 2, 0).Children(func() {
		processIcon(c, category, ink)
		processHeadingText(c, heading.title, metaFontSize, theme.TextMuted).Shrink(3)
		for _, tag := range heading.delta {
			tint := theme.Success
			if strings.HasPrefix(tag, "−") {
				tint = theme.Danger
			}
			// 保留正负号，颜色仅作辅助；深浅主题都沿用各自的墨色与语义色。
			processHeadingText(c, tag, hintFontSize, mix(theme.Text, tint, 0.7)).MaxWidthPercent(22).
				Padding(0, 3).Radius(3).Background(nrgba(mix(theme.Surface, tint, 0.12)))
		}
		if heading.state != "" {
			processHeadingText(c, heading.state, hintFontSize, ink)
		}
		if heading.elapsed != "" {
			// 耗时独立排版，不与状态共用省略号；窄窗优先收缩较长的操作名称。
			ui.Text(c, heading.elapsed).SingleLine().Shrink(0).FontSize(hintFontSize).TextColor(nrgba(ink))
		}
		if toggle != nil {
			ui.Box(c).Role(ui.RoleNone).Size(10, 12).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
				x, y, fg := r.X, r.Y, nrgba(theme.TextMuted)
				if expanded {
					p.Line(x+2, y+4, x+5, y+7, 1.4, fg)
					p.Line(x+5, y+7, x+8, y+4, 1.4, fg)
				} else {
					p.Line(x+3, y+3, x+6, y+6, 1.4, fg)
					p.Line(x+6, y+6, x+3, y+9, 1.4, fg)
				}
			})
		}
	})
	return row
}

func processHeadingText(c *ui.Context, text string, size float32, ink color.NRGBA) ui.Element {
	return ui.Text(c, text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).FontSize(size).TextColor(nrgba(ink))
}

func (v *TimelineView) reasoningRow(c *ui.Context, theme Theme, entry *timeline.Entry) {
	msg := locales.In(c.Locale())
	heading := reasoningHeading(msg, entry, c.Now())
	ink := theme.TextMuted
	if entry.Streaming {
		ink = theme.Accent
		if !entry.StartedAt.IsZero() {
			c.After(time.Second)
		}
	}
	var details func()
	if strings.TrimSpace(entry.Text) != "" {
		details = func() {
			// 长思考在行内滚动，不把后续消息挤出视口；短内容按实际高度展示。
			section := msg.ProcessReasoningDone()
			if entry.Streaming {
				section = msg.PhaseThinking()
			}
			ui.Scroll(c).FillWidth().MaxHeight(processReasoningMaxHeight).Scrollbars(true).Focusable().Label(section).Children(func() {
				// 只在展开时解析；不提供图片加载器，Markdown 图片只显示说明文字。
				palette := &markdown.Theme{FontSize: metaFontSize, Text: nrgba(theme.TextMuted), Strong: nrgba(theme.TextMuted), BlockSpacing: 0.5}
				options := &markdown.Options{Theme: palette, WrapCode: true, Reveal: &markdown.Reveal{Unit: markdown.AtOnce, Fade: -1}}
				if entry.Streaming {
					markdown.Stream(c, entry.Text, options)
				} else {
					markdown.View(c, entry.Text, options)
				}
			})
		}
	}
	v.processRow(c, theme, entry.ID, processReasoning, heading, ink, details)
}

func reasoningHeading(msg locales.Messages, entry *timeline.Entry, now time.Time) processHeading {
	heading := processHeading{title: msg.ProcessReasoningDone()}
	end := entry.EndedAt
	if entry.Streaming {
		heading.title, end = msg.ReasoningThinking(), now
	}
	if !entry.StartedAt.IsZero() && !end.IsZero() && !end.Before(entry.StartedAt) {
		heading.elapsed = processElapsed(msg, end.Sub(entry.StartedAt))
	}
	return heading
}

func processElapsed(msg locales.Messages, elapsed time.Duration) string {
	// 与 formatTurnDuration 同一套单位，保留一位小数。
	seconds := elapsed.Seconds()
	switch {
	case seconds < 1:
		return msg.DurationSeconds("<1")
	case seconds < 60:
		return msg.DurationSeconds(strconv.FormatFloat(seconds, 'f', 1, 64))
	case seconds < 3600:
		return msg.DurationMinutes(strconv.Itoa(int(seconds)/60), strconv.Itoa(int(seconds)%60))
	default:
		return msg.DurationHours(strconv.Itoa(int(seconds)/3600), strconv.Itoa(int(seconds)/60%60))
	}
}

func (v *TimelineView) toolRow(c *ui.Context, theme Theme, row Row) {
	locale := c.Locale()
	msg := locales.In(locale)
	tools, category := row.Tools, row.category
	first := tools[0]
	if category == processSubtask {
		v.subtaskRow(c, theme, row)
		return
	}
	if first.Tool == "skill_load" {
		v.skillRow(c, theme, first)
		return
	}
	status := groupStatus(tools)
	if len(tools) == 1 {
		heading := toolHeading(c, first)
		feedback := toolFeedbackLines(msg, first)
		var details func()
		if len(feedback) > 0 {
			details = func() { showToolFeedback(c, theme, feedback) }
		}
		v.processRow(c, theme, first.ID, category, heading, statusColor(theme, status), details)
		return
	}
	heading := processHeading{title: msg.ToolSteps(strconv.Itoa(len(tools)), category.label(locale))}
	if status != timeline.ToolDone {
		heading.state = processStatus(msg, status)
	}
	v.processRow(c, theme, first.ID, category, heading, statusColor(theme, status), func() {
		for _, tool := range tools {
			toolDetail(c, theme, tool)
		}
	})
}

func (v *TimelineView) skillRow(c *ui.Context, theme Theme, entry *timeline.Entry) {
	msg := locales.In(c.Locale())
	name := entry.SkillName
	if name == "" {
		name, _ = entry.ToolParams["name"].(string)
	}
	label := msg.ProcessSkill()
	if name = safeSkillName(name); name != "" {
		label = msg.ProcessSkillNamed(name)
	}
	status := entry.ToolStatus
	// 已观察到 skill.load 的成功通知；不要用推测状态覆盖显式的工具错误。
	if entry.SkillLoaded && (status == timeline.ToolRunning || status == timeline.ToolUnknown) {
		status = timeline.ToolDone
	}
	state := processStatus(msg, status)
	switch status {
	case timeline.ToolDone:
		state = msg.ProcessSkillLoaded()
	case timeline.ToolRunning:
		state = msg.PhaseLoadingSkill()
	}
	heading := processHeading{title: label, state: state, elapsed: toolElapsed(c, msg, entry)}
	v.processRow(c, theme, entry.ID, processSkill, heading, statusColor(theme, status), nil)
}

func processDetailText(c *ui.Context, theme Theme, text string) {
	ui.Text(c, text).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
}

func toolHeading(c *ui.Context, tool *timeline.Entry) processHeading {
	locale := c.Locale()
	msg := locales.In(locale)
	title := toolOperation(locale, tool)
	if target := toolTarget(tool); target != "" {
		title += " · " + target
	}
	return processHeading{title: title, state: processStatus(msg, tool.ToolStatus), elapsed: toolElapsed(c, msg, tool), delta: fileDeltaTags(tool)}
}

func toolDetail(c *ui.Context, theme Theme, tool *timeline.Entry) {
	ui.Column(c).Key(tool.ID).FillWidth().Gap(2).Children(func() {
		processHeadingRow(c, theme, toolCategory(tool.Tool), toolHeading(c, tool), statusColor(theme, tool.ToolStatus), false, nil)
		if feedback := toolFeedbackLines(locales.In(c.Locale()), tool); len(feedback) > 0 {
			ui.Column(c).FillWidth().Padding(0, 0, 2, processIndent).Gap(2).Children(func() {
				showToolFeedback(c, theme, feedback)
			})
		}
	})
}

func fileDeltaTags(tool *timeline.Entry) []string {
	var tags []string
	if tool.Tool != "editfile" && tool.Tool != "writefile" {
		return tags
	}
	// nil 是未知，不从内容、替换次数或另一项计数补出零值。
	if n := tool.ToolFeedback.AddedLines; n != nil {
		tags = append(tags, "+"+strconv.FormatInt(*n, 10))
	}
	if n := tool.ToolFeedback.RemovedLines; n != nil {
		tags = append(tags, "−"+strconv.FormatInt(*n, 10))
	}
	return tags
}

func toolFeedbackLines(msg locales.Messages, tool *timeline.Entry) []string {
	feedback := tool.ToolFeedback
	var lines []string
	if feedback.JobID != "" {
		lines = append(lines, msg.ProcessJobID(feedback.JobID))
	}
	addCount := func(label func(string) string, count *int64) {
		if count != nil {
			lines = append(lines, label(strconv.FormatInt(*count, 10)))
		}
	}
	addCount(msg.ProcessSearchMatchedFiles, feedback.MatchedFiles)
	addCount(msg.ProcessFilesystemEntries, feedback.Entries)
	// 工具行不显示输出正文，无需提示正文被截断。搜索结果不完整会影响匹配数的解读，单独保留提示。
	if feedback.Partial {
		lines = append(lines, msg.ToolTruncated())
	}
	return lines
}

func showToolFeedback(c *ui.Context, theme Theme, lines []string) {
	for _, line := range lines {
		processDetailText(c, theme, line)
	}
}

func groupStatus(tools []*timeline.Entry) timeline.ToolStatus {
	// 需要处理的审批优先，其次失败、运行中和未知；只以可信状态为准。
	for _, candidate := range []timeline.ToolStatus{timeline.ToolGuard, timeline.ToolFailed, timeline.ToolRejected,
		timeline.ToolRunning, timeline.ToolCancelled, timeline.ToolUnknown} {
		for _, tool := range tools {
			if tool.ToolStatus == candidate || (candidate == timeline.ToolUnknown && tool.ToolStatus == "") {
				return candidate
			}
		}
	}
	return timeline.ToolDone
}

func processStatus(msg locales.Messages, status timeline.ToolStatus) string {
	switch status {
	case timeline.ToolRunning:
		return msg.PhaseExecuting()
	case timeline.ToolFailed:
		return msg.ProcessFailed()
	case timeline.ToolRejected:
		return msg.ProcessRejected()
	case timeline.ToolGuard:
		return msg.ToolGuardWaiting()
	case timeline.ToolCancelled:
		return msg.RunCancelled()
	case timeline.ToolDone:
		return msg.ActionDone()
	default:
		return msg.ToolStatusUnknown()
	}
}

func statusColor(theme Theme, status timeline.ToolStatus) color.NRGBA {
	switch status {
	case timeline.ToolFailed, timeline.ToolRejected:
		return theme.Danger
	case timeline.ToolRunning, timeline.ToolGuard:
		return theme.Accent
	}
	return theme.TextMuted
}

func toolElapsed(c *ui.Context, msg locales.Messages, tool *timeline.Entry) string {
	if tool.Tool == "exec" {
		return execElapsed(msg, tool)
	}
	if tool.ToolStartedAt.IsZero() {
		return ""
	}
	end := tool.ToolEndedAt
	if tool.ToolStatus == timeline.ToolRunning || tool.ToolStatus == timeline.ToolGuard {
		// 没有新事件时仍刷新可见的计时，不在缺少起点时推测耗时。
		end = c.Now()
		c.After(time.Second)
	}
	return roundDuration(tool.ToolStartedAt, end, false)
}

// Exec timing comes only from the runtime's execution/job snapshot, never
// tool notification timestamps (which include approval and network delays).
func execElapsed(msg locales.Messages, tool *timeline.Entry) string {
	f := tool.ToolFeedback
	if f.ExecDurationMs == nil || tool.ToolStatus == timeline.ToolGuard || tool.ToolStatus == timeline.ToolRunning || tool.ToolStatus == timeline.ToolRejected {
		return ""
	}
	switch f.Action {
	case "run":
		background, _ := tool.ToolParams["background"].(bool)
		if background || f.JobID != "" || (f.ExecStatus != "exited" && f.ExecStatus != "timed_out" && f.ExecStatus != "cancelled") {
			return ""
		}
		// A cancelled background launch has no job ID; without the original
		// parameters it is indistinguishable from a foreground cancellation.
		if f.ExecStatus == "cancelled" && tool.ToolParams == nil {
			return ""
		}
		return execDuration(*f.ExecDurationMs)
	case "status", "stop":
		switch f.ExecStatus {
		case "running":
			return msg.ProcessExecJobElapsed(execDuration(*f.ExecDurationMs))
		case "exited", "stopped", "timed_out", "cancelled":
			return msg.ProcessExecJobTotal(execDuration(*f.ExecDurationMs))
		}
	}
	return ""
}

func execDuration(ms int64) string {
	if ms == 0 {
		return "<1ms"
	}
	if ms < 1000 {
		return fmt.Sprintf("%dms", ms)
	}
	if ms < 10000 {
		return fmt.Sprintf("%.1fs", float64(ms)/1000)
	}
	// Round using integer milliseconds so very large valid durations cannot
	// overflow time.Duration while rounding.
	s := (ms + 500) / 1000
	if s < 60 {
		return fmt.Sprintf("%ds", s)
	}
	if s < 3600 {
		return fmt.Sprintf("%dm%ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh%dm%ds", s/3600, s/60%60, s%60)
}

// roundDuration 不给缺少任一边界的条目补造耗时.
func roundDuration(started, ended time.Time, running bool) string {
	if running {
		ended = time.Now()
	}
	if started.IsZero() || ended.IsZero() || ended.Sub(started) < 100*time.Millisecond {
		return ""
	}
	elapsed := ended.Sub(started)
	if elapsed < 10*time.Second {
		return fmt.Sprintf("%.1fs", elapsed.Seconds())
	}
	return elapsed.Round(time.Second).String()
}
