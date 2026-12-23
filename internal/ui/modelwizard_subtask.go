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
	collapsibleField(c, &f.open, func(trigger ui.Element, open bool, progress float32) ui.Element {
		// 整行可点：左侧常驻标签，右侧是当前状态与箭头。
		// 只给一个文字按钮时，用户看不出这一行能展开。
		trigger = trigger.Label(msg.ModelSubtaskUse()).FillWidth().
			MinHeight(28).Padding(2, 0).Gap(6).Radius(6).Transition(hoverColorTransition)
		trigger.Children(func() {
			// 和其他表单标签同一字号：不设 FontSize。
			// 右侧状态是附加信息，用小一号的辅助字号。
			ui.Text(c, msg.ModelSubtaskUse()).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
				TextColor(nrgba(theme.Text))
			if !open {
				ui.Text(c, f.summary(msg)).Shrink(1).SingleLine().Ellipsis("…").
					FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
			disclosureChevronProgress(c, theme, progress)
		})
		return trigger
	}, func() {
		f.panel(c, theme, config, msg)
	})
}

// panel 画展开内容。
func (f *modelSubtaskFields) panel(c *ui.Context, theme Theme, config *protocol.ConfigParams, msg locales.Messages) {
	// 展开内容左缩进 12px，表示属于上面这一行；
	// 不用灰底卡片或竖线：前者像另一个分组，后者在 Row 里撑不起高度。
	ui.Column(c).FillWidth().Gap(7).Padding(0, 0, 0, 12).Children(func() {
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
