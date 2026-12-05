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
	// mono 用等宽字体渲染标题：分组内的命令用原文做标题，
	// 等宽才能看出命令结构，也和下面的完整命令块一致。
	mono bool
}

// processLead 是行首的视觉标记。
//
// 展开的分组里父行已经表明了类别，成员行再画一遍图标只会重复；
// 但成员行仍需要状态信号，所以用染色竖线代替图标。
type processLead uint8

const (
	leadIcon processLead = iota // 类别图标（顶层行）
	leadBar                     // 状态竖线（分组成员行）
)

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
	return processHeadingRowWithIcon(c, theme, category, heading, ink, expanded, toggle, leadIcon)
}

// processHeadingRowWithIcon 按 lead 决定行首标记。
func processHeadingRowWithIcon(c *ui.Context, theme Theme, category processCategory, heading processHeading, ink color.NRGBA, expanded bool, toggle func(), lead processLead) ui.Element {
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
		processLeadMark(c, category, ink, lead)
		processHeadingText(c, heading.title, metaFontSize, theme.TextMuted, heading.mono).Shrink(3)
		for _, tag := range heading.delta {
			tint := theme.Success
			if strings.HasPrefix(tag, "−") {
				tint = theme.Danger
			}
			// 保留正负号，颜色仅作辅助；深浅主题都沿用各自的墨色与语义色。
			processHeadingText(c, tag, hintFontSize, mix(theme.Text, tint, 0.7), false).MaxWidthPercent(22).
				Padding(0, 3).Radius(3).Background(nrgba(mix(theme.Surface, tint, 0.12)))
		}
		if heading.state != "" {
			// 状态是语义信息，不能被标题的省略号吃掉：不参与收缩。
			ui.Text(c, heading.state).SingleLine().Shrink(0).FontSize(hintFontSize).TextColor(nrgba(ink))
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

// processLeadMark 绘制行首标记，宽度固定为图标宽，保证同组各行左缘对齐。
func processLeadMark(c *ui.Context, category processCategory, ink color.NRGBA, lead processLead) {
	switch lead {
	case leadIcon:
		processIcon(c, category, ink)
	case leadBar:
		// 竖线随行高拉伸，2px 宽、居中于图标列；颜色来自状态。
		ui.Box(c).Role(ui.RoleNone).Width(15).Shrink(0).AlignSelf(ui.Stretch).Draw(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X + 6, Y: r.Y, W: 2, H: r.H}, nrgba(ink), 1)
		})
	}
}

func processHeadingText(c *ui.Context, text string, size float32, ink color.NRGBA, mono bool) ui.Element {
	el := ui.Text(c, text).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).FontSize(size).TextColor(nrgba(ink))
	if mono {
		// 分组内的命令保头保尾：连续同类命令的差异往往在后半段，
		// 尾部省略后每行看起来都一样。
		el.Font("monospace").TruncateMiddle()
	}
	return el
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
		var details func()
		// exec 展开看完整命令；其他工具只在有计数时展开。
		if command := singleToolCommand(first); command != "" {
			details = func() { showToolCommand(c, theme, command) }
		} else if feedback := toolFeedbackLines(msg, first); len(feedback) > 0 {
			details = func() { showToolFeedback(c, theme, feedback) }
		}
		v.processRow(c, theme, first.ID, category, heading, statusColor(theme, status), details)
		return
	}
	heading := processHeading{title: groupHeading(locale, msg, category, tools)}
	// 只有「需要你动手」或「正在进行」才占状态位：失败与拒绝已经由标题里的计数说明，
	// 再写一遍「失败」是重复，整组染色也会让一条异常看起来像全组都废了。
	switch status {
	case timeline.ToolGuard, timeline.ToolRunning:
		heading.state = processStatus(msg, status)
	}
	ink := theme.TextMuted
	if status == timeline.ToolGuard || status == timeline.ToolRunning {
		ink = statusColor(theme, status)
	}
	v.processRow(c, theme, first.ID, category, heading, ink, func() {
		for _, tool := range tools {
			toolDetail(c, theme, tool)
		}
	})
}

// groupHeading 只描述这组是什么、有没有需要处理的事，不替成员表态。
//
// 一条被拒不代表整组都失败，所以异常单独计数；全成功时只给构成，和折叠前的观感一致。
func groupHeading(locale string, msg locales.Messages, category processCategory, tools []*timeline.Entry) string {
	title := groupCount(locale, msg, category, len(tools))
	var rejected, failed int
	for _, tool := range tools {
		switch tool.ToolStatus {
		case timeline.ToolRejected:
			rejected++
		case timeline.ToolFailed:
			failed++
		}
	}
	if rejected > 0 {
		title += " · " + msg.ToolGroupRejected(rejected)
	}
	if failed > 0 {
		title += " · " + msg.ToolGroupFailed(failed)
	}
	return title
}

// groupCount 按类别给出成员数量，不重复说「步骤」和类别名。
func groupCount(locale string, msg locales.Messages, category processCategory, count int) string {
	switch category {
	case processCommands:
		return msg.ToolGroupCommands(count)
	case processFiles:
		return msg.ToolGroupFiles(count)
	case processFilesystem:
		return msg.ToolGroupFilesystem(count)
	case processSearch:
		return msg.ToolGroupSearch(count)
	case processNetwork:
		return msg.ToolGroupNetwork(count)
	case processExtensions:
		return msg.ToolGroupExtensions(count)
	default:
		return msg.ToolSteps(count, category.label(locale))
	}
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
	title := toolTitle(locale, tool)
	// 搜索匹配数与 HTTP 状态码是结果本身，放主行；展开看不到更多。
	for _, badge := range toolResultBadges(msg, tool) {
		title += " · " + badge
	}
	return processHeading{title: title, state: processStatus(msg, tool.ToolStatus), elapsed: toolElapsed(c, msg, tool), delta: fileDeltaTags(tool)}
}

// toolTitle 组合操作名与它的说明。
//
// exec 有 intent 时只显示 intent：「运行命令 · 运行测试」里两个「运行」
// 在说同一件事，读起来像口吃；类别由行首图标承担。intent 缺失时操作名
// 是唯一信息，必须保留，否则这一行只剩「完成」。
func toolTitle(locale string, tool *timeline.Entry) string {
	operation := toolOperation(locale, tool)
	detail := toolDetailLabel(tool)
	if detail == "" {
		return operation
	}
	if tool.Tool == "exec" {
		return detail
	}
	return operation + " · " + detail
}

// toolDetailLabel 返回操作名后面的说明。
//
// exec 没有天然目标，只有意图：Runtime 在 tool_start 公布了模型用用户语言写的一步意图，
// 它比命令原文简短、比从命令里猜程序名准确。意图缺失时不补造，也不猜白名单。
func toolDetailLabel(tool *timeline.Entry) string {
	if tool.Tool == "exec" {
		return tool.Intent
	}
	return toolTarget(tool)
}

// formatBytes 把字节数缩成 12B / 4.2KB / 1.1MB。
func formatBytes(n int64) string {
	switch {
	case n < 1024:
		return strconv.FormatInt(n, 10) + "B"
	case n < 1024*1024:
		return strconv.FormatFloat(float64(n)/1024, 'f', 1, 64) + "KB"
	default:
		return strconv.FormatFloat(float64(n)/(1024*1024), 'f', 1, 64) + "MB"
	}
}

// toolResultBadges 返回主行上的结果摘要：搜索匹配数、HTTP 状态与大小。
func toolResultBadges(msg locales.Messages, tool *timeline.Entry) []string {
	var badges []string
	if n := tool.ToolFeedback.MatchedFiles; n != nil {
		badges = append(badges, msg.ProcessSearchMatchedFiles(strconv.FormatInt(*n, 10)))
	}
	if status := tool.ToolFeedback.HTTPStatus; status > 0 {
		badges = append(badges, strconv.Itoa(status))
	}
	if n := tool.ToolFeedback.BodyBytes; n != nil {
		badges = append(badges, formatBytes(*n))
	}
	return badges
}

func toolDetail(c *ui.Context, theme Theme, tool *timeline.Entry) {
	msg := locales.In(c.Locale())
	// 分组内的命令用原文做标题：每行都叫「运行命令」时分不清哪条是哪条。
	// 完整命令已在标题里，不再重复一块。
	if command := singleToolCommand(tool); command != "" {
		ui.Column(c).Key(tool.ID).FillWidth().Gap(2).Children(func() {
			heading := toolHeading(c, tool)
			heading.title, heading.mono = command, true
			processHeadingRowWithIcon(c, theme, toolCategory(tool.Tool), heading, statusColor(theme, tool.ToolStatus), false, nil, leadBar)
			if reason := tool.GuardReason; reason != "" {
				processDetailText(c, theme, reason)
			}
		})
		return
	}
	ui.Column(c).Key(tool.ID).FillWidth().Gap(2).Children(func() {
		// 分组标题已经表明了类别，子行不重复图标，改用状态竖线。
		processHeadingRowWithIcon(c, theme, toolCategory(tool.Tool), toolHeading(c, tool), statusColor(theme, tool.ToolStatus), false, nil, leadBar)
		// 拒绝原因跟在出事的那一行后面，而不是让整组替它表态。
		if reason := tool.GuardReason; reason != "" {
			ui.Column(c).FillWidth().Padding(0, 0, 2, processIndent).Gap(2).Children(func() {
				processDetailText(c, theme, reason)
			})
		}
		if feedback := toolFeedbackLines(msg, tool); len(feedback) > 0 {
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
	// 已知的 0 也不展示：`+0 −3` 不如 `−3` 清楚，两个都是 0 时标题已经说明了操作。
	if n := tool.ToolFeedback.AddedLines; n != nil && *n > 0 {
		tags = append(tags, "+"+strconv.FormatInt(*n, 10))
	}
	if n := tool.ToolFeedback.RemovedLines; n != nil && *n > 0 {
		tags = append(tags, "−"+strconv.FormatInt(*n, 10))
	}
	return tags
}

// toolFeedbackLines 只返回主行放不下的补充信息。
//
// 搜索匹配数与 HTTP 状态已经在主行，这里不再重复；
// 「已截断」对用户没有行动价值，也不再展示。
func toolFeedbackLines(msg locales.Messages, tool *timeline.Entry) []string {
	feedback := tool.ToolFeedback
	var lines []string
	if feedback.JobID != "" {
		lines = append(lines, msg.ProcessJobID(feedback.JobID))
	}
	if feedback.Entries != nil {
		lines = append(lines, msg.ProcessFilesystemEntries(strconv.FormatInt(*feedback.Entries, 10)))
	}
	return lines
}

func showToolFeedback(c *ui.Context, theme Theme, lines []string) {
	for _, line := range lines {
		processDetailText(c, theme, line)
	}
}

// singleToolCommand 返回需要展开查看的完整命令。
//
// 只对前台 exec 有意义：后台与轮询的主行已经说清了动作，
// 展开一堆参数只会淹没结果。
func singleToolCommand(tool *timeline.Entry) string {
	if tool.Tool != "exec" || execOperation(tool) != "run" {
		return ""
	}
	command, _ := tool.ToolParams["command"].(string)
	if strings.TrimSpace(command) == "" {
		return ""
	}
	return command
}

// showToolCommand 展示完整命令：monospace、自动换行、限高内滚。
//
// 不截断命令本身：用户展开就是要看真实内容。与 Guard 卡同一做法。
// 必须显示滚动条：超过限高时内容仍在，但没有提示就会被误认为被截断。
func showToolCommand(c *ui.Context, theme Theme, command string) {
	ui.Scroll(c).FillWidth().MaxHeight(120).Scrollbars(true).Focusable().Label(locales.ProcessRunCommand()).Children(func() {
		ui.Text(c, command).FillWidth().Font("monospace").FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	})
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
