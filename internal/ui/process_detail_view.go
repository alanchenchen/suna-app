package ui

import (
	"strconv"
	"strings"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// showToolFields 画单工具展开后的「标签 —— 值」。
func showToolFields(c *ui.Context, theme Theme, fields []toolDetailField) {
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		for _, field := range fields {
			if field.label == "" {
				ui.Text(c, field.value).FillWidth().FontSize(hintFontSize).
					TextColor(nrgba(theme.TextFaint))
				continue
			}
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
				ui.Text(c, field.label).Width(52).Shrink(0).SingleLine().
					FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
				value := ui.Text(c, field.value).Grow(1).MinWidth(0).
					FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted)).Selectable()
				if field.mono {
					value.Font("monospace").TruncateMiddle()
				}
			})
		}
	})
}

// compactToolLine 画分组展开里的一行。
//
// 命令仍用原文做标题：每行都叫「运行命令」时分不清哪条是哪条，
// 完整命令已在标题里，不再重复一块。
func compactToolLine(c *ui.Context, theme Theme, msg locales.Messages, tool *timeline.Entry) {
	if command := singleToolCommand(tool); command != "" {
		heading := toolHeading(c, tool)
		heading.title, heading.mono = command, true
		// 取消收起时的“成功不写耗时”：分组已经是展开态，与单行展开同一尺度。
		heading.elapsedLive = true
		ui.Column(c).Key(tool.ID).FillWidth().Gap(2).Children(func() {
			processHeadingRowWithIcon(c, theme, toolCategory(tool.Tool), heading, statusColor(theme, tool.ToolStatus), false, nil, leadBar)
			if reason := tool.GuardReason; reason != "" {
				processDetailText(c, theme, reason)
			}
		})
		return
	}
	// 后台与轮询没有命令可展：主行放动作，任务 ID 跟在下面。
	if tool.Tool == "exec" && tool.ToolFeedback.JobID != "" {
		ui.Column(c).Key(tool.ID).FillWidth().Gap(2).Children(func() {
			processHeadingRowWithIcon(c, theme, toolCategory(tool.Tool), toolHeading(c, tool), statusColor(theme, tool.ToolStatus), false, nil, leadBar)
			processDetailText(c, theme, msg.ProcessJobID(tool.ToolFeedback.JobID))
		})
		return
	}
	ink := statusColor(theme, tool.ToolStatus)
	// 分组里也要能看出每行做了什么：只给叶名时分不清是读、改还是删。
	// 组标题只说类别与数量，具体动作留给每一行。
	title := toolTitle(c.Locale(), tool)
	// 与单行一致：结果本身（匹配数、状态码、字节数）不进主标题就会在组里丢掉。
	for _, badge := range toolResultBadges(msg, tool) {
		title += " · " + badge
	}
	detail := compactToolHint(msg, tool)
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
			FontSize(metaFontSize).TextColor(nrgba(ink)).
			Tooltip(joinTooltip(title, tool))
		// 与单行一致：增删行数是结果本身，不能只在单行里有、进组就丢。
		for _, tag := range fileDeltaTags(tool) {
			tint := theme.Success
			if strings.HasPrefix(tag, "−") {
				tint = theme.Danger
			}
			ui.Text(c, tag).Shrink(0).SingleLine().FontSize(hintFontSize).
				TextColor(nrgba(mix(theme.Text, tint, 0.7)))
		}
		// 异常带文字：只靠颜色区分时，色弱用户看不出哪一行出了问题。
		if tool.ToolStatus != timeline.ToolDone {
			ui.Text(c, processStatus(msg, tool.ToolStatus)).Shrink(0).SingleLine().
				FontSize(hintFontSize).TextColor(nrgba(ink))
		}
		if detail != "" {
			// 允许收缩：URL 这类长参数不能撑破行宽，超宽时中段省略。
			ui.Text(c, detail).Shrink(1).MinWidth(0).MaxWidthPercent(40).SingleLine().Ellipsis("…").
				FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
		// 用时放在同一行最右：展开不额外加行，也便于横向比较哪步慢。
		if elapsed := toolElapsed(c, msg, tool); elapsed != "" {
			ui.Text(c, elapsed).Shrink(0).SingleLine().
				FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		}
	})
	// 拒绝原因与任务 ID 跟在出事的那一行后面，而不是让整组替它表态。
	if reason := tool.GuardReason; reason != "" {
		ui.Column(c).FillWidth().Padding(0, 0, 2, processIndent).Children(func() {
			processDetailText(c, theme, reason)
		})
	}
}

// compactToolHint 只取分组里最有区分度的一项：范围或标志。
//
// 路径在标题里已有，跳过它避免一行出现两种路径表达。
//
// MCP 工具的参数是一整段 JSON，放在行上没有区分度又很长，
// 只给参数个数；要看具体内容就展开那一行。
func compactToolHint(msg locales.Messages, tool *timeline.Entry) string {
	if strings.HasPrefix(tool.Tool, "mcp__") {
		count := 0
		for name, value := range tool.ToolParams {
			if value == nil || name == "" {
				continue
			}
			count++
		}
		if count > 0 {
			return msg.ProcessMCPParamCount(strconv.Itoa(count))
		}
		return ""
	}
	for _, field := range toolDetailFields(msg, tool) {
		if field.label == msg.ProcessDetailPath() || field.label == msg.ProcessDetailSource() {
			continue
		}
		return field.value
	}
	return ""
}

// joinTooltip 让悬停能看到完整路径：分组里为了不刷屏只显示叶名。
func joinTooltip(title string, tool *timeline.Entry) string {
	if path, _ := tool.ToolParams["path"].(string); strings.TrimSpace(path) != "" {
		return path
	}
	if source, _ := tool.ToolParams["source"].(string); strings.TrimSpace(source) != "" {
		return source
	}
	return title
}
