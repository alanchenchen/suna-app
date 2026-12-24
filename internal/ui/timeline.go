package ui

import (
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

type TimelineView struct {
	md     markdown.Options
	theme  Theme
	viewer imageViewer
	// images 是 Markdown 图片的解码位图缓存，按绝对路径作键；
	// 只在 UI 线程读写，切会话时清空。
	images map[string]*mdImage
	// 只在 UI 线程读写。
	cwd func() string
	// locale 是当前界面语言，供链接右键菜单取文案。
	locale string
	// expanded 记录已展开的工具行 ID；由 Screen 持有，跨帧保持。
	expanded map[string]bool
	// visibleRows 是可滚动的最近历史行数，不是实际构建的行数。
	// 新消息与“加载更早”都扩大窗口，避免挤掉用户正在看的旧行。
	visibleRows int
	historyRows int
	loadEarlier bool
	// 投影仅供 UI 线程使用；不为滚动或状态提示逐帧重建历史。
	historySource   *timeline.Timeline
	historyRevision uint64
	entries         []*timeline.Entry
	rows            []Row
	// sessionID 是当前绘制的会话，用于把 attachment:<name> 拼回附件目录。
	// 只在 UI 线程读写，不跨会话复用。
	sessionID string
	// bodyInset 是正文行自己的左右边距，工具行不参与。
	// List 只留最小内边距，正文靠它限宽居中。
	bodyInset float32
}

// 行窗口参数。
const (
	// defaultVisibleRows 是打开会话时可滚动的最近历史行数。
	defaultVisibleRows = 200
	// loadMoreRows 是每次“加载更早”追加的行数。
	loadMoreRows = 200
	// listInset 是消息列表的最小左右内边距。
	// 正文行在此基础上再加 bodyInset；工具行只用这一层，
	// 所以大窗下命令和代码块能比正文宽。
	listInset float32 = 16
)

// bodyLineHeight 是正文行高。
//
// 用户消息与助手正文必须用同一个值：两套行高放在同一屏里，
// 读起来会像两种字体，虽然字号其实一样。
const bodyLineHeight float32 = 1.65

func NewTimelineView() *TimelineView {
	return &TimelineView{
		expanded: make(map[string]bool),
		// Runtime 已合并 delta；不再二次排队显示旧段，避免工具和状态先于正文跳出。
		// 行高对齐用户消息：markdown 默认 1.5 比消息气泡的 1.65 紧，同屏可见。
		md: markdown.Options{
			Reveal: &markdown.Reveal{Unit: markdown.AtOnce},
			Theme:  &markdown.Theme{LineHeight: bodyLineHeight},
		},
	}
}

// SetTheme 按当前配色更新 Markdown 主题：回复的样式跟随窗口明暗，
// 不改变解析或流式节奉。
func (v *TimelineView) SetTheme(theme Theme) {
	v.theme = theme
	v.md.Theme = assistantMarkdownTheme(theme)
	// 独立成段的图片由自定义块接管：默认渲染的图片不能点击放大。
	if v.md.Block == nil {
		v.md.Block = v.markdownImageBlock
	}
	if v.md.Code == nil {
		v.md.Code = map[string]func(*ui.Context, *markdown.CodeBlockView){
			"diff":  v.diffCodeBlock,
			"patch": v.diffCodeBlock,
		}
	}
}

func (v *TimelineView) SetCWD(cwd func() string) {
	v.cwd = cwd
	onLink, menu := mdLinkOptions(func() string { return v.locale }, cwd, func(target string) {
		// 设了 OnLink 后 MyGo 不再自己滚锚点，把目标写回 Options 并递版本号，
		// 同一标题再点一次也能重新滚。
		v.md.Anchor = target
		v.md.AnchorVersion++
	})
	v.md.OnLink, v.md.LinkMenu = onLink, menu
}

func (v *TimelineView) SetExpanded(expanded map[string]bool) {
	v.expanded = expanded
}

func (v *TimelineView) resetHistory() {
	v.visibleRows, v.historyRows = 0, 0
	v.loadEarlier = false
	clear(v.expanded)
	// 换会话后相对路径可能指向别的文件，旧缓存不能复用；位图占内存，
	// 也在这里一起释放。
	clear(v.images)
	v.historySource, v.historyRevision, v.entries, v.rows = nil, 0, nil, nil
}

func (v *TimelineView) history(source *timeline.Timeline) []Row {
	if v.historySource != source {
		v.resetHistory()
		v.historySource = source
	}
	entries, revision, changedFrom := source.RefreshEntries(v.entries, v.historyRevision)
	v.entries, v.historyRevision = entries, revision
	switch {
	case changedFrom == -1:
	case changedFrom > 0 && len(v.rows) > 0:
		// 最后一个条目是正文（不是分组工具），仅替换其版本。
		v.rows[len(v.rows)-1].Entry = entries[changedFrom]
	case len(entries) == 0:
		v.rows = nil
	default:
		v.rows = buildRows(entries, v.rows)
	}
	return v.rows
}

// viewHistory 只构建视口内的消息。List 按消息 ID 锚定，因此向前翻页时
// 保留当前阅读位置；Justify(End) 让不足一屏的消息仍然贴底。
func (v *TimelineView) viewHistory(c *ui.Context, theme Theme, padding float32, sessionID string, list *ui.ListState, position *ui.ScrollState, source *timeline.Timeline, tail func(*ui.Context)) {
	// 绘制期间用同一会话 ID 解析附件路径；切会话时由调用方重置历史。
	v.sessionID = sessionID
	v.locale = c.Locale()
	// List 只留最小内边距，正文行自己撑出阅读宽度。
	v.bodyInset = max(0, padding-listInset)
	rows := v.history(source)
	switch {
	case v.historyRows == 0:
		v.visibleRows = min(defaultVisibleRows, len(rows))
	case len(rows) > v.historyRows:
		v.visibleRows += len(rows) - v.historyRows
	default:
		v.visibleRows = min(v.visibleRows, len(rows))
	}
	v.historyRows = len(rows)

	hidden := len(rows) - v.visibleRows
	if v.loadEarlier {
		v.loadEarlier = false
		if reveal := min(hidden, loadMoreRows); reveal > 0 {
			v.visibleRows += reveal
			hidden -= reveal
			// 被点击的入口是旧列表首行，不应成为定位锚点。把原首条消息
			// 留在视口顶部，新揭示的内容在它上方，需要继续向上滚动。
			anchor := reveal
			if hidden > 0 {
				anchor++ // 新列表仍有一个加载行。
			}
			list.ScrollTo(anchor, ui.Start)
		}
	}
	rows = rows[len(rows)-v.visibleRows:]
	start := 0
	if hidden > 0 {
		start = 1
	}
	n := start + len(rows)
	if tail != nil {
		n++
	}
	list.Key = func(i int) any {
		if i < start {
			return struct{ historyHead bool }{true}
		}
		if i == start+len(rows) {
			return struct{ liveStatus bool }{true}
		}
		row := rows[i-start]
		if row.Entry != nil {
			return row.Entry.ID
		}
		return row.Tools[0].ID
	}
	ui.List(c.Key(sessionID), list, n).Grow(1).FillWidth().Justify(ui.End).
		Padding(chatTopInset, listInset, 12, listInset).TrackScroll(position).Focusable().
		Rows(func(row ui.ListRow) {
			ctx := row.Context
			switch i := row.Index - start; {
			case i < 0:
				ui.Row(ctx).FillWidth().Justify(ui.Center).Children(func() {
					quietTextAction(ctx, theme, locales.In(ctx.Locale()).LoadEarlier(), true).OnClick(func() {
						v.loadEarlier = true
					})
				})
			case i == len(rows):
				// 进度行跟正文同一缩进：List 只留了最小内边距，
				// 不补上会贴在左边缘，和上面的消息错开一截。
				ui.Column(ctx).FillWidth().Padding(0, v.bodyInset).Children(func() {
					tail(ctx)
				})
			default:
				v.row(ctx, theme, rows[i])
			}
		})
}

// 每条带稳定的 Key，让 Transition 能识别“新行入场”而不是每帧重建：
// 消息出现时淡入并轻微上浮，与 AGENTS.md 约定的三种动效一致。
func (v *TimelineView) row(c *ui.Context, theme Theme, row Row) {
	if row.Tools != nil {
		// 工具行与正文同一右边界：展开面板里是长路径与任务文本，
		// 再往右就会被窗口裁掉，也让每一行的右缘参差不齐。
		// 命令行与代码块在内部自己限高滚动，不靠行宽撑。
		ui.Column(c).Key("tools:"+row.Tools[0].ID).FillWidth().
			Padding(0, v.bodyInset).Children(func() {
			v.toolRow(c, theme, row)
		})
		return
	}
	entry := row.Entry
	// 正文类行自己留出阅读边距，工具行不留：
	// 命令、路径和代码块在大窗下需要更宽，跟正文挤在同一个窄栏里会被截断。
	body := func(draw func()) {
		ui.Column(c).Key("body:"+entry.ID).FillWidth().Padding(0, v.bodyInset).Children(draw)
	}
	switch entry.Kind {
	case timeline.KindUser:
		body(func() { v.userRow(c, theme, entry) })
	case timeline.KindAssistant:
		body(func() { v.assistantRow(c, theme, entry, row.TurnDuration) })
	case timeline.KindReasoning:
		body(func() { v.reasoningRow(c, theme, entry) })
	case timeline.KindSkillLoad:
		v.skillRow(c, theme, entry)
	case timeline.KindTurnDuration:
		// 没有可挂靠的上一行时才单独成行。
		body(func() { renderTurnDuration(c, theme, entry) })
	case timeline.KindCompact:
		body(func() { renderCompactRow(c, theme, entry) })
	}
}

// enterMotion 是消息入场的初始位移（DIP）。
const enterMotion float32 = 6

// 用弹簧而不是固定时长：流式追加时行高持续变化，弹簧能保持连续。
func enterTransition() ui.ElementTransition {
	return ui.ElementTransition{
		Enter:    &ui.Motion{Y: enterMotion, Opacity: 0},
		Duration: 240 * time.Millisecond,
		Ease:     ui.EaseOut,
	}
}

// 左右布局：用户消息靠右、带底色块，助手回复靠左、无底色。
// 宽度限制在 78%，保证长消息不会拉成细长条，同时与助手回复
// 形成清晰的位置对比。
func (v *TimelineView) userRow(c *ui.Context, theme Theme, entry *timeline.Entry) {
	ui.Row(c).Key(entry.ID).FillWidth().Padding(0, 0, 18, 0).
		Transition(enterTransition()).Justify(ui.End).Children(func() {
		ui.Column(c).MaxWidthPercent(userBubbleWidth).Padding(10, 14).Radius(14).
			Background(nrgba(theme.Surface)).
			// 极淡的描边与投影：气泡从背景里轻轻浮起，不至于像一块平贴的灰布。
			Border(1, nrgba(withAlpha(theme.Border, 0xCC))).
			Shadow(0, 1, 3, 0, nrgba(theme.Shadow)).Gap(8).Children(func() {
			// 快照的 Parts 与实时 UserParts 同形：都用结构化块，
			// 不再从 Content 字符串里拆媒体摘要。
			parts := entry.UserParts
			if len(parts) == 0 {
				parts = entry.SnapshotParts
			}
			if len(parts) != 0 {
				for i, part := range parts {
					switch part.Type {
					case "text":
						userMessageText(c.Key(i), theme, part.Text)
					case "image":
						renderImageAttachment(c.Key(i), theme, mediaFromPart(part.Source), &v.viewer, v.sessionID)
					}
				}
				return
			}
			userMessageText(c, theme, entry.Text)
		})
	})
}

func userMessageText(c *ui.Context, theme Theme, text string) {
	if text != "" {
		ui.Text(c, text).Selectable().FontSize(bodyFontSize).TextColor(nrgba(theme.Text)).LineHeight(bodyLineHeight)
	}
}

// 流式时保留 Markdown 增量渲染，并在末尾画一个闪烁光标：没有它，
// 用户分不清是模型还在写、还是已经卡住。该段完成后才提供复制。
//
// 底部一行放本轮用时与复制按钮：用时靠左、按钮靠右。
// 没有用时时按钮仍靠右，不占额外行。
func (v *TimelineView) assistantRow(c *ui.Context, theme Theme, entry *timeline.Entry, turnDuration *timeline.Entry) {
	ui.Column(c).Key(entry.ID).FillWidth().Padding(6, 0, 14, 0).
		Transition(enterTransition()).Children(func() {
		if entry.Streaming {
			markdown.Stream(c, streamingSource(c, entry.Text), &v.md)
			return
		}
		markdown.View(c, entry.Text, &v.md)
		if entry.Text == "" && turnDuration == nil {
			return
		}
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Transition(replyTailTransition).Children(func() {
			if turnDuration != nil {
				renderTurnDurationInline(c, theme, turnDuration)
			} else {
				// 没有用时时把按钮推到右边：外层 Row 里没有可撑开的元素，
				// 不补 Spacer 图标会贴在左边。
				ui.Spacer(c).Grow(1)
			}
			if entry.Text != "" {
				replyCopyAction(c, theme, entry.ID, entry.Text)
			}
		})
	})
}

// streamingCursor 是一条细竖线，接在流式正文末尾。
//
// 用字符而不是单独的元素：独立元素会另起一行，看起来像掉在正文外的方块。
// 用 1/8 块而不是半块：半块在比例字体里几乎是一个实心方块，比正文重得多。
const streamingCursor = "\u258f"

// streamingSource 在流式正文末尾追加闪烁光标。
//
// 用半周期亮/灭而不是透明度渐变：光标是离散的存在信号，渐隐反而像内容在动。
// Reduce Motion 下保持常亮，不动。
func streamingSource(c *ui.Context, text string) string {
	const period = 1060 * time.Millisecond
	// Reduce Motion 下光标常亮，不需要闪烁帧。
	if c.Preferences().ReduceMotion {
		return text + streamingCursor
	}
	lit := (c.Now().UnixNano()/(int64(period)/2))%2 == 0
	// 下一个半周期再画一帧，让闪烁继续。
	c.After(period / 2)
	if !lit {
		return text
	}
	return text + streamingCursor
}

// InteractionView 是唯一有视觉重量的元素：必须显眼，因为用户必须就地决策。
type InteractionView struct {
	// draft 是当前交互的草稿与请求状态，按交互 ID 保留。
	// 只在 UI 线程读写。
	draftID string
	draft   decisionDraft
}

// stateFor 返回该交互的决策状态；换了交互就重置。
func (v *InteractionView) stateFor(interaction *timeline.Interaction) *decisionDraft {
	if v.draftID != interaction.ID {
		v.draftID, v.draft = interaction.ID, decisionDraft{}
	}
	return &v.draft
}

// decisionDraft 只属于当前卡片。回复成功也不主动关闭卡片；等待 Runtime 的 resolved 通知。
type decisionDraft struct {
	wasActionable bool
	result        <-chan error
	accepted      bool
	err           error
}

// build 把一次交互拆成输入卡需要的决策区。
//
// onReply 接收所显示的交互，不能把迟到的点击应用到另一张卡。
func (v *InteractionView) build(c *ui.Context, theme Theme, interaction *timeline.Interaction, onReply func(*timeline.Interaction, string, string) <-chan error) *decisionView {
	if interaction == nil {
		return nil
	}
	title := locales.GuardTitle()
	form := decisionApprove
	switch interaction.Kind {
	case protocol.RunWaitingAsk:
		title = locales.PhaseWaitingAsk()
		// 观察者不能回复，也就没有可输入的答案框。
		if interaction.AllowCustom && interaction.CanReply {
			form = decisionAnswer
		} else {
			form = decisionChoose
		}
	case protocol.RunWaitingGuard:
	default:
		return nil
	}
	// 决策状态按交互 ID 挂在视图上：决策区与输入卡共用一张卡，
	// 没有独立元素可承载 ui.Local，而请求结果必须跨帧保留。
	state := v.stateFor(interaction)
	select {
	case state.err = <-state.result:
		state.result = nil
		state.accepted = state.err == nil
	default:
	}
	actionable := interaction.CanReply && interaction.ID != "" && onReply != nil
	focus := actionable && !state.wasActionable
	state.wasActionable = actionable
	busy := state.result != nil || state.accepted
	submit := func(decision, answer string) bool {
		if actionable && state.result == nil && !state.accepted {
			if result := onReply(interaction, decision, answer); result != nil {
				state.result = result
				state.err = nil
				return true
			}
		}
		return false
	}
	view := &decisionView{form: form, title: title, busy: busy, answered: state.accepted}
	view.draw = func() {
		heading := ui.Text(c, title).Role(ui.RoleHeading).Level(2).
			FontSize(hintFontSize).Bold().TextColor(nrgba(theme.TextMuted))
		switch interaction.Kind {
		case protocol.RunWaitingGuard:
			v.guard(c, theme, interaction, heading, actionable, focus, busy, submit)
		default:
			v.ask(c, theme, interaction, state, actionable, focus, busy, submit)
		}
		if interaction.CanReply && state.err != nil {
			ui.Text(c, locales.ErrorReply()+state.err.Error()).Role(ui.RoleAlert).
				FontSize(hintFontSize).TextColor(nrgba(theme.Danger))
		}
	}
	// 回答模式下输入框需要知道问题与焦点，并复用卡片的提交路径，
	// 这样处理中与失败状态都由卡片显示。
	if form == decisionAnswer {
		view.question = interaction.Question
		view.focus = focus
		view.answer = func(text string) bool { return submit("", text) }
	}
	view.actions = func() {
		// 观察者只能看，不给可点的决定。
		if !actionable {
			return
		}
		switch form {
		case decisionApprove:
			// 不允许输入：拒绝/允许就是这一行的动作。
			// 主操作（允许）用实心强调色，拒绝保持描边，主次一眼可辨。
			// 不推 Spacer：右侧留给停止按钮。
			reject := ui.Button(c, locales.ActionReject()).Disabled(busy).
				Transition(hoverColorTransition)
			allow := ui.PrimaryButton(c, locales.ActionAllow()).Disabled(busy).
				Transition(hoverColorTransition)
			actionCursor(reject, !busy).OnClick(func() { submit(timeline.GuardReject, "") })
			actionCursor(allow, !busy).OnClick(func() { submit(timeline.GuardApprove, "") })
		case decisionChoose:
			// 只能选选项：选项就是动作，底部不再重复标题。
		}
	}
	return view
}

// validInteractionReply 只允许当前交互声明的回复，不用 run 的 can_control 推断 can_reply。
func validInteractionReply(current *timeline.Interaction, decision, answer string) bool {
	if current == nil || !current.CanReply || current.ID == "" {
		return false
	}
	switch current.Kind {
	case protocol.RunWaitingGuard:
		return answer == "" && (decision == timeline.GuardApprove || decision == timeline.GuardReject)
	case protocol.RunWaitingAsk:
		if decision != "" || strings.TrimSpace(answer) == "" {
			return false
		}
		if current.AllowCustom {
			return true
		}
		for _, option := range current.Options {
			if answer == option {
				return true
			}
		}
	}
	return false
}

// guard 绘制工具确认卡。公开 tcp-client.md §7 只允许 approve/reject；
// confirm 是 agent.tool_guard 的等待状态，不是回复，也不能用 reject 取消 run。
func (v *InteractionView) guard(c *ui.Context, theme Theme, interaction *timeline.Interaction, heading ui.Element, actionable, focus, busy bool, submit func(string, string) bool) {
	tool := ui.Text(c, interaction.Tool).FontSize(bodyFontSize).Bold().TextColor(nrgba(theme.Text))
	heading.DescribedBy(tool)
	if interaction.Reason != "" {
		reason := ui.Text(c, interaction.Reason).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		heading.DescribedBy(reason)
	}
	if review := interaction.ReviewMessage; review != "" || interaction.ReviewCode != "" {
		if review == "" {
			review = interaction.ReviewCode
		}
		ui.Text(c, review).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
	}
	if len(interaction.ToolParams) > 0 {
		// 审批时用户必须看清将要执行什么；命令单独一行，其余参数折叠为键值行，
		// 不把整段 JSON 直接贴给用户。
		ui.Scroll(c).FillWidth().MaxHeight(120).Focusable().Label(interaction.Tool).Children(func() {
			ui.Column(c).FillWidth().Gap(2).Children(func() {
				if command, ok := interaction.ToolParams["command"].(string); ok && command != "" {
					ui.Text(c, command).FillWidth().Font("monospace").FontSize(metaFontSize).
						TextColor(nrgba(theme.Text)).Selectable()
				}
				for _, key := range sortedParamKeys(interaction.ToolParams) {
					if key == "command" {
						continue
					}
					value := formatParamValue(interaction.ToolParams[key])
					if value == "" {
						continue
					}
					ui.Text(c, key+": "+value).FillWidth().FontSize(metaFontSize).
						TextColor(nrgba(theme.TextMuted)).Selectable()
				}
			})
		})
	}
	if !actionable {
		return
	}
	// 焦点落在提示而非决定上；出现卡片时按回车不会批准或拒绝工具。
	heading.TabStop(false)
	if focus {
		heading.Focus()
	}
}

// ask 并列显示预设选项和自由回答；观察者可以读到选项，但没有回复控件。
func (v *InteractionView) ask(c *ui.Context, theme Theme, interaction *timeline.Interaction, state *decisionDraft, actionable, focus, busy bool, submit func(string, string) bool) {
	question := ui.Text(c, interaction.Question).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
	if actionable && !interaction.AllowCustom {
		question.TabStop(false)
		if focus {
			question.Focus()
		}
	}
	if len(interaction.Options) > 0 {
		ui.Row(c).FillWidth().Wrap().Gap(8).Children(func() {
			for _, option := range interaction.Options {
				if strings.TrimSpace(option) == "" {
					continue
				}
				if !actionable {
					ui.Text(c, option).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
					continue
				}
				// 长选项必须换行：ui.Button 的文字是单行，长文本会冲出卡片。
				// 用 ButtonBase 自己画外观，保证长短选项长得一样。
				// Shrink(1) 是换行的前提：ButtonBase 默认 Shrink(0)，
				// 按钮不收缩，里面的文字就没有宽度约束，不会换行。
				button := ui.ButtonBase(c).Label(option).Disabled(busy).
					Shrink(1).MaxWidthPercent(100).Padding(6, 12).Radius(8).
					Background(nrgba(theme.SurfaceRaised)).Border(1, nrgba(theme.Border))
				if !busy {
					button.Cursor(ui.CursorPointer)
				}
				if button.Hovered() || button.Focused() {
					button.Background(nrgba(theme.Surface))
				}
				button.Children(func() {
					// 多行文本要显式给行数：默认单行会直接截断。
					ui.Text(c, option).FontSize(metaFontSize).TextColor(nrgba(theme.Text)).
						Lines(1, 6).Wrap().Shrink(1).MinWidth(0)
				})
				actionCursor(button, !busy).DescribedBy(question).
					OnClick(func() { submit("", option) })
			}
		})
	}
}
