package ui

import (
	"strings"

	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
)

type processCategory uint8

const (
	processReasoning processCategory = iota
	processCommands
	processFiles
	processFilesystem
	processSearch
	processNetwork
	processExtensions
	processOther
	processSkill
	processSubtask
)

// Row 是时间线渲染单元。Tools[0] 始终是行的锚点；对子任务，它可能是最早观察到的子工具。
type Row struct {
	Entry       *timeline.Entry
	Tools       []*timeline.Entry
	category    processCategory
	subtaskRoot *timeline.Entry
	children    []*timeline.Entry
}

// BuildRows 只合并原始顺序中连续的同类工具。子任务以父 ID 聚合到首次观察的位置，
// 不移动其它顶层条目；即使子工具并未新增一行，也必须切断顶层工具分组。
func BuildRows(entries []*timeline.Entry) []Row {
	return buildRows(entries, nil)
}

func buildRows(entries []*timeline.Entry, rows []Row) []Row {
	if cap(rows) < len(entries) {
		rows = make([]Row, 0, len(entries)+len(entries)/4)
	} else {
		clear(rows) // 释放旧条目和分组切片的引用，再复用行缓冲。
		rows = rows[:0]
	}
	// 快照可能只有无名父结果；子工具的父 ID 仍足以确认对应的条目。
	var referencedParents map[string]bool
	for _, e := range entries {
		if e.Kind == timeline.KindTool && e.SubtaskParent != "" {
			if referencedParents == nil {
				referencedParents = make(map[string]bool)
			}
			referencedParents[e.SubtaskParent] = true
		}
	}
	var subtasks map[string]int
	previousWasTool := false
	for _, e := range entries {
		if e.Kind != timeline.KindTool {
			rows = append(rows, Row{Entry: e})
			previousWasTool = false
			continue
		}

		category := toolCategory(e.Tool)
		if e.SubtaskParent != "" || category == processSubtask || (e.Tool == "" && referencedParents[e.ID]) {
			parent := e.SubtaskParent
			if parent == "" {
				parent = e.ID
			}
			i, ok := subtasks[parent]
			if !ok {
				if subtasks == nil {
					subtasks = make(map[string]int)
				}
				i = len(rows)
				subtasks[parent] = i
				rows = append(rows, Row{Tools: []*timeline.Entry{e}, category: processSubtask})
			}
			if e.SubtaskParent != "" {
				rows[i].children = append(rows[i].children, e)
			} else {
				rows[i].subtaskRoot = e
			}
			previousWasTool = false
			continue
		}

		if previousWasTool && category.groupable() && rows[len(rows)-1].category == category {
			last := &rows[len(rows)-1]
			last.Tools = append(last.Tools, e)
		} else {
			rows = append(rows, Row{Tools: []*timeline.Entry{e}, category: category})
		}
		previousWasTool = true
	}
	return rows
}

func (category processCategory) groupable() bool {
	switch category {
	case processCommands, processFiles, processFilesystem, processSearch, processNetwork, processExtensions:
		return true
	}
	return false
}

// 用 Runtime 公布的工具名分类，不凭意图、命令内容或结果猜测。
func toolCategory(tool string) processCategory {
	switch tool {
	case "exec":
		return processCommands
	case "readfile", "read_image", "writefile", "editfile":
		return processFiles
	case "filesystem", "listdir":
		return processFilesystem
	case "search":
		return processSearch
	case "http":
		return processNetwork
	case "skill_load", "skill_start":
		return processSkill
	case "spawn":
		return processSubtask
	}
	if strings.HasPrefix(tool, "mcp__") {
		return processExtensions
	}
	return processOther
}

func (category processCategory) label(locale string) string {
	msg := locales.In(locale)
	switch category {
	case processCommands:
		return msg.ProcessCommands()
	case processFiles:
		return msg.ProcessFiles()
	case processFilesystem:
		return msg.ProcessFilesystem()
	case processSearch:
		return msg.ProcessSearch()
	case processNetwork:
		return msg.ProcessNetwork()
	case processExtensions:
		return msg.ProcessExtensions()
	case processSkill:
		return msg.ProcessSkill()
	case processSubtask:
		return msg.ProcessSubtask()
	default:
		return msg.ProcessOther()
	}
}
