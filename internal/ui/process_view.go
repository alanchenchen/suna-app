package ui

import (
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
	// stateQuiet 表示状态只进无障碍标签，不画在行上。
	// 成功的行不写“完成”：一轮里绝大多数都成功，逐行写明只会淹没异常。
	stateQuiet bool
	// elapsedLive 表示耗时即使收起也要显示：执行中、失败、拒绝都值得看，
	// 只有成功与等待用户不需要。
	elapsedLive bool
	// mono 用等宽字体渲染标题：分组内的命令用原文做标题，
	// 等宽才能看出命令结构，也和下面的完整命令块一致。
	mono bool
	// pulse 表示行首图形正在“运行中”：呼吸脉动，提示还在进行。
	pulse bool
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
		collapsible(c, v.expanded[id], func(open bool) {
			if open {
				v.expanded[id] = true
			} else {
				delete(v.expanded, id)
			}
		}, func(trigger ui.Element, open bool, progress float32) ui.Element {
			trigger = trigger.Role(ui.RoleDisclosure).Label(heading.label()).Radius(5).
				Cursor(ui.CursorPointer).Transition(hoverColorTransition)
			return processHeadingRowContent(c, theme, category, heading, ink, open, trigger, true, leadIcon, func() {
				disclosureChevronProgress(c, theme, progress)
			})
		}, func() {
			// 左右都缩进：面板不越过标题行的右边界。
			ui.Column(c).FillWidth().Padding(0, processIndent, 4, processIndent).Gap(4).Children(details)
		})
	})
}
func processHeadingRow(c *ui.Context, theme Theme, category processCategory, heading processHeading, ink color.NRGBA, expanded bool, toggle func()) ui.Element {
	return processHeadingRowWithIcon(c, theme, category, heading, ink, expanded, toggle, leadIcon)
}

// processHeadingRowWithIcon 按 lead 决定行首标记。
func processHeadingRowWithIcon(c *ui.Context, theme Theme, category processCategory, heading processHeading, ink color.NRGBA, expanded bool, toggle func(), lead processLead) ui.Element {
	row := ui.Row(c)
	interactive := toggle != nil
	if toggle != nil {
		row = ui.ButtonBase(c).Role(ui.RoleDisclosure).Label(heading.label()).Expanded(expanded).Radius(5).
			Cursor(ui.CursorPointer).Transition(hoverColorTransition).OnClick(toggle)
	}
	var chevron func()
	if interactive {
		chevron = func() { disclosureChevron(c, theme, expanded) }
	}
	return processHeadingRowContent(c, theme, category, heading, ink, expanded, row, interactive, lead, chevron)
}

// processHeadingRowContent 在给定行容器上排版标题内容。
func processHeadingRowContent(c *ui.Context, theme Theme, category processCategory, heading processHeading, ink color.NRGBA, expanded bool, row ui.Element, interactive bool, lead processLead, chevron func()) ui.Element {
	if interactive && (row.Hovered() || row.Focused()) {
		row.Background(nrgba(theme.Surface))
	}
	// 收起时完成的耗时并进展开面板，见 processRow；这里只在执行中或已展开时画。
	showElapsed := heading.elapsed != "" && (heading.elapsedLive || expanded)
	row = row.AlignSelf(ui.Start).MaxWidthPercent(100).Justify(ui.Start).AlignItems(ui.Center).Gap(7).Padding(2, 4, 2, 0)
	row.Children(func() {
		processLeadMark(c, category, ink, lead, heading.pulse)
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
		if heading.state != "" && !heading.stateQuiet {
			// 状态是语义信息，不能被标题的省略号吃掉：不参与收缩。
			ui.Text(c, heading.state).SingleLine().Shrink(0).FontSize(hintFontSize).TextColor(nrgba(ink))
		}
		if showElapsed {
			// 耗时独立排版，不与状态共用省略号；窄窗优先收缩较长的操作名称。
			ui.Text(c, heading.elapsed).SingleLine().Shrink(0).FontSize(hintFontSize).TextColor(nrgba(ink))
		}
		if chevron != nil {
			// 用 SVG 而不是 Painter.Line：紧凑行里手画线可能不足一像素，
			// 整条会消失，只剩一个点。
			chevron()
		}
	})
	return row
}

func processLeadMark(c *ui.Context, category processCategory, ink color.NRGBA, lead processLead, pulse bool) {
	switch lead {
	case leadIcon:
		processIcon(c, category, ink, pulse)
	case leadBar:
		// 竖线随行高拉伸，2px 宽、居中于图标列；颜色来自状态。
		box := ui.Box(c).Role(ui.RoleNone).Width(15).Shrink(0).AlignSelf(ui.Stretch)
		// 状态色变化（运行→完成/失败）平滑过渡，不硬切。
		animated := box.AnimateColor("state-ink", nrgba(ink), ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut})
		box.Draw(func(p *ui.Painter, r ui.Rect) {
			c := withAlphaColor(animated, pulseAlpha(p, pulse))
			p.Fill(ui.Rect{X: r.X + 6, Y: r.Y, W: 2, H: r.H}, c, 1)
		})
	}
}

// withAlphaColor 把前景色按 0..255 的 alpha 乘上透明度。
func withAlphaColor(c ui.Color, a uint8) ui.Color {
	return c.Alpha(float32(c.A) * float32(a) / 255)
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
	// 思考行没有目标信息，时间就是它唯一的进度信号，收起时也要看得到。
	heading.elapsedLive = true
	heading.pulse = entry.Streaming
	return heading
}

func processElapsed(msg locales.Messages, elapsed time.Duration) string {
	return formatElapsed(msg, elapsed)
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
		switch {
		case singleToolCommand(first) != "":
			// exec 展开看完整命令。
			command := singleToolCommand(first)
			details = func() { showToolCommand(c, msg, theme, command) }
		case first.Tool == "askuser" && first.AskAnswer != "":
			// askuser 展开看用户选了什么；问题在参数里，不重复。
			answer := first.AskAnswer
			details = func() { showAskAnswer(c, theme, answer) }
		default:
			// 其余工具都能展开：主行只放能区分这一行的信息，
			// 具体路径、范围、标志都在展开里。
			if fields := toolDetailFields(msg, first); len(fields) > 0 {
				details = func() { showToolFields(c, theme, fields) }
			}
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
		// 分组里每个工具一行：叶名 + 关键参数 + 状态色。
		// 展开不是详情页，扫读能看出“哪几个、成没成”就够了。
		for _, tool := range tools {
			compactToolLine(c, theme, msg, tool)
		}
	})
}

// groupHeading 只描述这组是什么、有没有需要处理的事，不替成员表态。
//
// 异常单独计数：一条被拒不代表整组都失败，全部成功时只给构成。
// 已停止与未知也算异常：不计数会让这一组看起来全部正常。
func groupHeading(locale string, msg locales.Messages, category processCategory, tools []*timeline.Entry) string {
	title := groupCount(locale, msg, category, len(tools))
	counts := map[timeline.ToolStatus]int{}
	for _, tool := range tools {
		counts[tool.ToolStatus]++
	}
	if n := counts[timeline.ToolRejected]; n > 0 {
		title += " · " + msg.ToolGroupRejected(n)
	}
	if n := counts[timeline.ToolFailed]; n > 0 {
		title += " · " + msg.ToolGroupFailed(n)
	}
	if n := counts[timeline.ToolCancelled]; n > 0 {
		title += " · " + msg.ToolGroupCancelled(n)
	}
	if n := counts[timeline.ToolUnknown]; n > 0 {
		title += " · " + msg.ToolGroupUnknown(n)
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
	heading.elapsedLive = status == timeline.ToolRunning
	heading.pulse = status == timeline.ToolRunning
	// 技能行也能展开：路径与来源范围在参数里，看不到就只能猜。
	var details func()
	if fields := toolDetailFields(msg, entry); len(fields) > 0 {
		details = func() { showToolFields(c, theme, fields) }
	}
	v.processRow(c, theme, entry.ID, processSkill, heading, statusColor(theme, status), details)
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
	h := processHeading{title: title, state: processStatus(msg, tool.ToolStatus),
		elapsed: toolElapsed(c, msg, tool), delta: fileDeltaTags(tool)}
	// 成功静默：一轮里绝大多数行都是完成，逐行写会把异常淹没。
	// 异常（失败、拒绝、等待、执行中、未知）仍带文字。
	h.stateQuiet = tool.ToolStatus == timeline.ToolDone
	h.pulse = tool.ToolStatus == timeline.ToolRunning
	// 收起的行不占耗时，只留成功的（已进展开）；但失败要能看出
	// 是 3 秒报错还是 60 秒超时。等待用户不在其中：那是等人，不是在跑。
	h.elapsedLive = tool.ToolStatus != timeline.ToolDone && tool.ToolStatus != timeline.ToolGuard &&
		tool.ToolStatus != timeline.ToolUnknown
	return h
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
func showToolCommand(c *ui.Context, msg locales.Messages, theme Theme, command string) {
	ui.Scroll(c).FillWidth().MaxHeight(120).Scrollbars(true).Focusable().Label(msg.ProcessRunCommand()).Children(func() {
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
	// askuser 的“执行”就是等人回答，时长是等待而不是本步耗时，与 Guard 同理。
	if tool.Tool == "askuser" {
		return ""
	}
	// Runtime 上报的执行段耗时是权威值：它不含审批等待，与本地观察到的时间区间不同。
	if tool.ToolDurationSet && tool.ToolStatus != timeline.ToolGuard && tool.ToolStatus != timeline.ToolRunning {
		return execDuration(msg, tool.ToolDurationMs)
	}
	if tool.ToolStartedAt.IsZero() {
		return ""
	}
	end := tool.ToolEndedAt
	// 只对真正在执行的工具计时。ToolGuard 是“等人”，不是“在跑”：
	// 继续累加会让人以为它卡住了。
	if tool.ToolStatus == timeline.ToolRunning {
		// 没有新事件时仍刷新可见的计时，不在缺少起点时推测耗时。
		end = c.Now()
		c.After(time.Second)
	}
	return roundDuration(msg, tool.ToolStartedAt, end, false)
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
		return execDuration(msg, *f.ExecDurationMs)
	case "status", "stop":
		switch f.ExecStatus {
		case "running":
			return msg.ProcessExecJobElapsed(execDuration(msg, *f.ExecDurationMs))
		case "exited", "stopped", "timed_out", "cancelled":
			return msg.ProcessExecJobTotal(execDuration(msg, *f.ExecDurationMs))
		}
	}
	return ""
}

func execDuration(msg locales.Messages, ms int64) string {
	return formatElapsed(msg, time.Duration(ms)*time.Millisecond)
}

// roundDuration 不给缺少任一边界的条目补造耗时.
func roundDuration(msg locales.Messages, started, ended time.Time, running bool) string {
	if running {
		ended = time.Now()
	}
	if started.IsZero() || ended.IsZero() || ended.Sub(started) < 100*time.Millisecond {
		return ""
	}
	return formatElapsed(msg, ended.Sub(started))
}

// showAskAnswer 展示用户对 askuser 的回答。
//
// 问题已经在卡片里问过，这里只给答案；但要有标签，
// 否则单看一行文字看不出它是“我当时的回答”。
func showAskAnswer(c *ui.Context, theme Theme, answer string) {
	msg := locales.In(c.Locale())
	ui.Scroll(c).FillWidth().MaxHeight(120).Scrollbars(true).Focusable().Label(msg.ProcessAskAnswer()).Children(func() {
		ui.Column(c).FillWidth().Gap(2).Children(func() {
			ui.Text(c, msg.ProcessAskAnswer()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			ui.Text(c, answer).FillWidth().FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted)).Selectable()
		})
	})
}
