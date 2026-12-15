package ui

import (
	"image/color"
	"strconv"
	"strings"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

const processSubtaskMaxHeight = 360

// subtaskRow 画一次子任务。
//
// 主行不展开也说明三件事：在做什么（task 首行）、做了几步、当前什么状态。
// 完整任务、模型、可用工具与步骤都在展开里。
func (v *TimelineView) subtaskRow(c *ui.Context, theme Theme, row Row) {
	locale := c.Locale()
	msg := locales.In(locale)
	section := msg.ProcessSubtask()
	heading := processHeading{title: section}
	status := timeline.ToolUnknown
	missingParent := row.subtaskRoot == nil
	var capabilities []string
	var task, taskFull, model string
	if parent := row.subtaskRoot; parent != nil {
		status = parent.ToolStatus
		heading.elapsed = toolElapsed(c, msg, parent)
		taskFull = subtaskTaskText(parent.ToolParams["task"])
		task = subtaskSummary(taskFull)
		model = subtaskModelRef(parent.ToolParams["model"])
		capabilities = subtaskCapabilities(parent.ToolParams["tools"])
	} else {
		// 父行缺失（attach 到运行中的子任务）：只按子行能证明的事归并，
		// 不推断「完成」——两个工具调用之间本来就可能看不到父行。
		status = subtaskStatusFromChildren(row.children)
	}
	heading.state = processStatus(msg, status)
	heading.stateQuiet = status == timeline.ToolDone
	// 父行缺失且子行没有任何方向时，不写「状态未知」：
	// 那只是快照没带父行，不是真的出了问题。
	if missingParent && status == timeline.ToolUnknown {
		heading.state = ""
	}
	// 步数始终给：它比状态更能说明里面还有多少东西可看。
	heading.title = subtaskTitle(locale, msg, task, len(row.children))

	var details func()
	if taskFull != "" || model != "" || len(capabilities) > 0 || len(row.children) > 0 {
		details = func() {
			ui.Scroll(c).FillWidth().MaxHeight(processSubtaskMaxHeight).Scrollbars(true).Focusable().Label(section).Children(func() {
				ui.Column(c).FillWidth().Gap(8).Children(func() {
					if taskFull != "" {
						subtaskField(c, theme, "task", msg.ProcessSubtaskTask(), taskFull, false)
					}
					if model != "" {
						subtaskField(c, theme, "model", msg.ProcessSubtaskModel(), model, true)
					}
					if len(capabilities) > 0 {
						subtaskCapabilityLine(c, theme, capabilities)
					}
					if len(row.children) > 0 {
						ui.Column(c).Key("children").FillWidth().Gap(4).Children(func() {
							for _, child := range row.children {
								subtaskChildRow(c, theme, child)
							}
						})
					}
				})
			})
		}
	}
	v.processRow(c, theme, row.Tools[0].ID, processSubtask, heading, statusColor(theme, status), details)
}

// subtaskTitle 组合「子任务 · 状态占位 · 步数 · 任务摘要」。
//
// 状态由 heading.state 单独排版，这里只放名称、步数与摘要。
func subtaskTitle(locale string, msg locales.Messages, task string, steps int) string {
	title := msg.ProcessSubtask()
	if steps > 0 {
		title += " · " + msg.ProcessSubtaskSteps(strconv.Itoa(steps))
	}
	if task != "" {
		title += " · " + task
	}
	_ = locale
	return title
}

// subtaskStatusFromChildren 从子工具归并状态。
//
// 只断言方向明确的两件事：有在跑就是还在跑，有失败就给计数。
// 全部完成时不推断「完成」：子任务可能正处于两次调用之间。
func subtaskStatusFromChildren(children []*timeline.Entry) timeline.ToolStatus {
	failed := false
	for _, child := range children {
		switch child.ToolStatus {
		case timeline.ToolRunning, timeline.ToolGuard:
			return timeline.ToolRunning
		case timeline.ToolFailed, timeline.ToolRejected, timeline.ToolCancelled:
			failed = true
		}
	}
	if failed {
		return timeline.ToolFailed
	}
	return timeline.ToolUnknown
}

func subtaskChildRow(c *ui.Context, theme Theme, child *timeline.Entry) {
	// 子工具保持平铺：子行是批量列表，每行都靠操作名区分。
	// 不在这里过滤内容：目标名照实显示，遮掉会让人看不出这一步动了什么。
	title := toolOperation(c.Locale(), child)
	if detail := toolDetailLabel(child); detail != "" {
		title += " · " + detail
	}
	msg := locales.In(c.Locale())
	heading := processHeading{title: title, state: processStatus(msg, child.ToolStatus),
		elapsed: toolElapsed(c, msg, child)}
	heading.stateQuiet = child.ToolStatus == timeline.ToolDone
	heading.elapsedLive = child.ToolStatus != timeline.ToolDone && child.ToolStatus != timeline.ToolGuard &&
		child.ToolStatus != timeline.ToolUnknown
	ui.Column(c).Key(child.ID).FillWidth().Children(func() {
		processHeadingRow(c, theme, toolCategory(child.Tool), heading, statusColor(theme, child.ToolStatus), false, nil)
	})
}

// subtaskField 画展开面板里的一个字段。
//
// 三个字段用同一套层级：字段名比内容小一号、更淡，内容才是主体。
// mono 给模型 ref 这类标识符，等宽比比例字体好读。
func subtaskField(c *ui.Context, theme Theme, key, label, value string, mono bool) {
	subtaskFieldColor(c, theme, key, label, value, mono, theme.Text)
}

// subtaskFieldColor 让调用方指定值的颜色，用于把静态配置降一级。
func subtaskFieldColor(c *ui.Context, theme Theme, key, label, value string, mono bool, ink color.NRGBA) {
	ui.Column(c).Key(key).FillWidth().Children(func() {
		ui.Text(c, label).FillWidth().SingleLine().FontSize(11).TextColor(nrgba(theme.TextFaint))
		el := ui.Text(c, value).Selectable().FillWidth().FontSize(metaFontSize).
			TextColor(nrgba(ink)).Padding(3, 0, 0, 0)
		if mono {
			el.Font("monospace")
		}
	})
}

// subtaskCapabilities 只接受 spawn 的结构化工具 ID 列表；不能从这些参数确认授权。
func subtaskCapabilities(value any) []string {
	tools, ok := value.([]any) // TCP 和 attach 都以 JSON 解码该字段。
	if !ok {
		return nil
	}
	seen := make(map[string]bool)
	var capabilities []string
	for _, candidate := range tools {
		name, ok := candidate.(string)
		if !ok {
			return nil
		}
		if seen[name] {
			continue
		}
		switch name {
		case "exec", "readfile", "read_image", "listdir", "writefile", "editfile", "filesystem", "search", "http":
		default:
			if _, _, ok := processMCPNames(name); !ok {
				return nil
			}
		}
		seen[name] = true
		capabilities = append(capabilities, name)
	}
	return capabilities
}

// subtaskCapabilityLine 把可用工具平铺成一行。
//
// 不做第二层折叠：工具名很短，多到换行也比多点一次好。
func subtaskCapabilityLine(c *ui.Context, theme Theme, capabilities []string) {
	locale := c.Locale()
	names := make([]string, 0, len(capabilities))
	for _, name := range capabilities {
		names = append(names, subtaskCapabilityName(locale, name))
	}
	// 字段名不带数量：下面列的名字自己说明有几个，重复一遍反而像状态。
	label := locales.In(locale).ProcessSubtaskAvailableTools()
	// 比模型淡一级：可用工具是静态配置，步骤才是这一轮的实际过程。
	subtaskFieldColor(c, theme, "capabilities", label, strings.Join(names, " · "), false, theme.TextMuted)
}

func subtaskCapabilityName(locale, name string) string {
	switch name {
	case "exec":
		return locales.In(locale).ProcessRunCommand()
	case "http":
		return "HTTP"
	default:
		return toolOperation(locale, &timeline.Entry{Tool: name})
	}
}
