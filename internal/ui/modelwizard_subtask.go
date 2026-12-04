package ui

import (
	"slices"
	"strings"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 空的 subtask_for 表示不限制主模型，不是禁用子任务。
// 未编辑的字段保持 Runtime 原值，包括旧配置里的格式。
type modelSubtaskFields struct {
	open, limited       bool
	patterns, strengths string
}

func modelSubtaskFrom(model protocol.ConfigModel) modelSubtaskFields {
	return modelSubtaskFields{limited: len(model.SubtaskFor) != 0,
		patterns: strings.Join(model.SubtaskFor, ", "), strengths: strings.Join(model.Strengths, ", ")}
}

func (f *modelSubtaskFields) view(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	msg := locales.In(c.Locale())
	// 带箭头的行：纯文字看不出可以展开。
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		trigger := quietTextAction(c, theme, msg.ModelSubtaskUse(), true).
			Role(ui.RoleDisclosure).Expanded(f.open).AlignSelf(ui.Start)
		trigger.OnClick(func() { f.open = !f.open })
		// 收起时用一句话说清当前状态，不用展开也知道是什么。
		if !f.open {
			ui.Text(c, f.summary(msg)).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
				FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
	})
	if !f.open {
		return
	}
	ui.Column(c).FillWidth().Gap(7).Padding(8).Radius(7).Background(nrgba(theme.Surface)).Children(func() {
		ui.Text(c, msg.ModelSubtaskMainModels()).FontSize(metaFontSize).FillWidth()
		choice := msg.ModelSubtaskAll()
		if f.limited {
			choice = msg.ModelSubtaskSelected()
		}
		dropdownAction(c, theme, choice, true, theme.Text).AlignSelf(ui.Start).PopoverMenuButton(func(m *ui.Menu) {
			if m.Item(msg.ModelSubtaskAll()).Radio(!f.limited).Chosen() {
				f.limited = false
			}
			if m.Item(msg.ModelSubtaskSelected()).Radio(f.limited).Chosen() {
				f.limited = true
			}
		})
		if f.limited {
			ui.Text(c, msg.ModelSubtaskPatterns()).FontSize(metaFontSize).FillWidth()
			ui.TextInput(c, &f.patterns).Label(msg.ModelSubtaskPatterns()).FillWidth()
			if config != nil && len(config.Models) > 0 {
				dropdownAction(c, theme, msg.ModelSubtaskChoose(), true, theme.TextMuted).AlignSelf(ui.Start).PopoverMenuButton(func(m *ui.Menu) {
					selected := splitModelList(f.patterns)
					for _, model := range config.Models {
						ref := model.Ref()
						if m.Item(ref).ID(ref).Checked(slices.Contains(selected, ref)).Chosen() {
							if slices.Contains(selected, ref) {
								selected = slices.DeleteFunc(selected, func(s string) bool { return s == ref })
							} else {
								selected = append(selected, ref)
							}
							f.patterns = strings.Join(selected, ", ")
						}
					}
				})
			}
			processDetailText(c, theme, msg.ModelSubtaskPatternHint())
		}
		processDetailText(c, theme, msg.ModelSubtaskSelfHint())
		ui.Text(c, msg.ModelStrengths()).FontSize(metaFontSize).FillWidth()
		ui.TextInput(c, &f.strengths).Label(msg.ModelStrengths()).FillWidth()
		processDetailText(c, theme, msg.ModelStrengthsHint())
	})
}

// summary 用一句话说清当前配置，收起时也能看懂。
func (f modelSubtaskFields) summary(msg locales.Messages) string {
	if !f.limited {
		return msg.ModelSubtaskSummaryAll()
	}
	if patterns := splitModelList(f.patterns); len(patterns) > 0 {
		return msg.ModelSubtaskSummarySelected(strings.Join(patterns, ", "))
	}
	return msg.ModelSubtaskSummarySelected("")
}

func splitModelList(text string) []string {
	values := []string{} // 非 nil 空列表在 wire 上是 []，用于明确清空。
	for raw := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == ',' || r == '，' || r == '\n' }) {
		if value := strings.TrimSpace(raw); value != "" && !slices.Contains(values, value) {
			values = append(values, value)
		}
	}
	return values
}

func (f modelSubtaskFields) changes(before protocol.ConfigModel) (strengths, subtaskFor *[]string, valid bool) {
	original := modelSubtaskFrom(before)
	if f.strengths != original.strengths {
		if values := splitModelList(f.strengths); !slices.Equal(values, before.Strengths) {
			strengths = &values
		}
	}
	if f.limited == original.limited && (!f.limited || f.patterns == original.patterns) {
		return strengths, nil, true
	}
	values := []string{}
	if f.limited {
		values = splitModelList(f.patterns)
		if len(values) == 0 {
			return nil, nil, false
		}
	}
	if !slices.Equal(values, before.SubtaskFor) {
		subtaskFor = &values
	}
	return strengths, subtaskFor, true
}
