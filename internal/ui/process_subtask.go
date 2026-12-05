package ui

import (
	"strconv"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

const processSubtaskMaxHeight = 208

func (v *TimelineView) subtaskRow(c *ui.Context, theme Theme, row Row) {
	locale := c.Locale()
	msg := locales.In(locale)
	section := msg.ProcessSubtask()
	heading := processHeading{title: section}
	status := timeline.ToolUnknown
	var capabilities []string
	var task, model string
	if parent := row.subtaskRoot; parent != nil {
		status = parent.ToolStatus
		heading.state = processStatus(msg, status)
		heading.elapsed = toolElapsed(c, msg, parent)
		// 实时 params 和未压缩的 attach arguments 都进入 ToolParams。压缩摘要没有这些字段；
		// 不从 intent、结果、会话模型或子工具补造任务元数据。
		task = subtaskDescription(parent.ToolParams["task"])
		model = subtaskModelRef(parent.ToolParams["model"])
		capabilities = subtaskCapabilities(parent.ToolParams["tools"])
	} else {
		// 只看到子工具时，子工具状态不能代替父任务的状态。
		heading.state = msg.ToolStatusUnknown()
	}

	var details func()
	if task != "" || model != "" || len(capabilities) > 0 || len(row.children) > 0 {
		details = func() {
			ui.Scroll(c).FillWidth().MaxHeight(processSubtaskMaxHeight).Scrollbars(true).Focusable().Label(section).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					if task != "" {
						subtaskField(c, theme, "task", msg.ProcessSubtaskTask(), task)
					}
					if model != "" {
						subtaskField(c, theme, "model", msg.ProcessSubtaskModel(), model)
					}
					if len(capabilities) > 0 {
						subtaskCapabilityList(c, theme, capabilities)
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

func subtaskChildRow(c *ui.Context, theme Theme, child *timeline.Entry) {
	// 子工具保持平铺，只展示操作、安全目标及状态，不展开参数、反馈或结果。
	// 与顶层行不同，这里保留操作名：子行是批量列表，每行都靠操作名区分。
	title := toolOperation(c.Locale(), child)
	if detail := toolDetailLabel(child); detail != "" && !opaqueProcessText(detail) && !sensitiveSubtaskText(detail) {
		title += " · " + detail
	}
	heading := processHeading{title: title, state: processStatus(locales.In(c.Locale()), child.ToolStatus)}
	ui.Column(c).Key(child.ID).FillWidth().Children(func() {
		processHeadingRow(c, theme, toolCategory(child.Tool), heading, statusColor(theme, child.ToolStatus), false, nil)
	})
}

func subtaskField(c *ui.Context, theme Theme, key, label, value string) {
	ui.Column(c).Key(key).FillWidth().Gap(2).Children(func() {
		processDetailText(c, theme, label)
		ui.Text(c, value).Selectable().FillWidth().FontSize(metaFontSize).TextColor(nrgba(theme.Text))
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

func subtaskCapabilityList(c *ui.Context, theme Theme, capabilities []string) {
	locale := c.Locale()
	label := locales.In(locale).ProcessSubtaskRequestedTools(strconv.Itoa(len(capabilities)))
	root := ui.Column(c).Key("capabilities").FillWidth().Gap(3)
	open := ui.Local(root, "open", func() bool { return false })
	root.Children(func() {
		trigger := processHeadingRow(c, theme, processOther, processHeading{title: label}, theme.TextMuted, *open, func() { *open = !*open })
		if *open {
			list := ui.Column(c).Role(ui.RoleList).Label(label).FillWidth().Padding(0, 0, 4, processIndent).Gap(3)
			list.Children(func() {
				for _, name := range capabilities {
					capability := subtaskCapabilityName(locale, name)
					ui.Text(c, capability).Role(ui.RoleListItem).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
				}
			})
			trigger.Controls(list)
		}
	})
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
