package ui

import (
	"bytes"
	"image/color"
	"image/png"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// Composer 是输入区：一个浮起的输入卡片 + 圆形发送按钮。
//
// 它是界面上唯一有实体感的元素：白底、柔和投影、圆角。
// 其余部分靠排版与留白，不用卡片。
type Composer struct {
	draft string
	// clearGeneration 每清空一次就加一，用作输入框的 Key。
	// 原生输入法提交后，编辑器会把自己当作权威，外部清空会被覆盖；
	// 换 Key 让它重建，新编辑器从空值开始。
	clearGeneration uint64
	// focus 表示输入框应获得焦点。
	focus bool
	// attachments 是待发送的图片，发送后清空。图片先留在内存，
	// 等会话创建后再写入附件目录，避免空会话与暂存文件。
	attachments []attachment
	// stagedChat hides the attached chat until the new draft's first send is accepted.
	stagedChat bool
	// createdSessionID is retained after a failed first send so retry does not create another chat.
	createdSessionID string
	parkedChat       *stagedComposerDraft
	chatDrafts       map[string]composerDraft
	// action carries a completion from the worker. Only the view thread applies it.
	action       <-chan func()
	cancellingID string
	// dragOver 表示有文件悬停在输入区上方。
	// pendingClear 表示回答已发出、等结果；成功才清空框里的草稿。
	pendingClear bool
	dragOver     bool
	// onResume 是失败后继续 run 的回调，由 Screen 注入。
	onResume func(runID string)
	// onSteerRemove 是撤回排队消息的回调，由 Screen 注入。
	onSteerRemove func(id string)
}

type composerDraft struct {
	text   string
	images []attachment
}

type stagedComposerDraft struct {
	composerDraft
	cwd       string
	sessionID string
	modelRef  string
}

func (c *Composer) rememberDraft(sessionID string) {
	if sessionID == "" || c.stagedChat {
		return
	}
	if c.draft == "" && len(c.attachments) == 0 {
		delete(c.chatDrafts, sessionID)
		return
	}
	if c.chatDrafts == nil {
		c.chatDrafts = make(map[string]composerDraft)
	}
	c.chatDrafts[sessionID] = composerDraft{c.draft, c.attachments}
}

func (c *Composer) restoreDraft(sessionID string) {
	draft := c.chatDrafts[sessionID]
	delete(c.chatDrafts, sessionID)
	c.draft, c.attachments = draft.text, draft.images
	c.focus = true
}

// restoreReturned 把退回草稿的正文并回输入框。
//
// 与 TUI 一致：退回内容放在前面，用户已经重新打的字保留在后面。
func (c *Composer) restoreReturned(texts []string) {
	restored := false
	for _, text := range texts {
		text = strings.TrimSpace(text)
		if text == "" {
			continue
		}
		if strings.TrimSpace(c.draft) == "" {
			c.draft = text
		} else {
			c.draft = text + "\n" + c.draft
		}
		restored = true
	}
	// 只有真的退回了内容才抢焦点：否则每帧都会把焦点从 Guard/AskUser 抢回来。
	if restored {
		c.focus = true
	}
}

func (c *Composer) busy() bool { return c.action != nil }

// startAction runs I/O without touching view state. Notify requests a frame
// after the result is ready; finishAction applies it at the start of that frame.
func (c *Composer) startAction(notify func(), work func() func()) {
	done := make(chan func(), 1)
	c.action = done
	go func() {
		done <- work()
		notify()
	}()
}

func (c *Composer) finishAction() {
	select {
	case apply := <-c.action:
		c.action = nil
		apply()
	default:
	}
}

func NewComposer() *Composer { return &Composer{focus: true} }

func (c *Composer) Draft() string { return c.draft }

func (c *Composer) Attachments() []attachment { return c.attachments }

// Clear 清空草稿与附件。
//
// 同时推进清空代次：输入框的 Key 变一次，编辑器重建，
// 否则原生输入法提交过的内容会把它覆盖回去。
func (c *Composer) Clear() {
	c.draft = ""
	c.attachments = nil
	c.clearGeneration++
}

// decisionView 是输入卡上方的决策区。
//
// 决策与输入共用一张卡：它们属于同一次交互，分成两块会让用户
// 不知道在哪里回答。form 决定底部动作行的形态。
type decisionView struct {
	// form 是底部动作行的形态。
	form decisionForm
	draw func()
	// actions 绘制底部动作行；nil 表示用输入框那一行。
	actions func()
	// question 是等待回答的问题，用作输入框的描述；空表示不是回答模式。
	question string
	// focus 表示这一帧应把焦点交给输入框。
	focus bool
	// answer 提交一次自定义回答；返回是否真的发出，
	// 由卡片决定处理中状态，输入框据此决定要不要清空。
	answer func(string) bool
	// title 与 busy 挂到整张卡上，供无障碍与测试识别。
	title string
	busy  bool
	// answered 表示上一次回答已被接受；输入框据此清空，
	// 但失败时保留草稿以便重试。
	answered bool
}

// decisionForm 是输入卡底部动作行的形态。
type decisionForm uint8

const (
	// decisionNone 是普通输入：文本框与发送/停止按钮。
	decisionNone decisionForm = iota
	// decisionApprove 是 Guard：不允许输入，动作行换成拒绝/允许。
	decisionApprove
	// decisionAnswer 是 AskUser 且允许自定义：输入框就是回答框。
	decisionAnswer
	// decisionChoose 是 AskUser 且只能选选项：动作行换成选项。
	decisionChoose
)

// View 把决策与输入画成一张卡：Guard 时不允许输入，就不画输入框；
// AskUser 允许自定义时，主输入框就是回答框。
func (c *Composer) View(ctx *ui.Context, theme Theme, run *timeline.Run, steering []*timeline.Steering, decision *decisionView, onSend func(text string), onSteer func(text string), onCancel func(), padding float32, footer ...func()) {
	c.ViewWithDrag(ctx, theme, run, steering, decision, false, onSend, onSteer, onCancel, padding, footer...)
}

// ViewWithDrag 同 View，额外接收“文件悬在窗口其他位置”的状态。
//
// 无论落在窗口哪里，结果都进输入卡，所以卡上的高亮要两处取或。
func (c *Composer) ViewWithDrag(ctx *ui.Context, theme Theme, run *timeline.Run, steering []*timeline.Steering, decision *decisionView, windowDrag bool, onSend func(text string), onSteer func(text string), onCancel func(), padding float32, footer ...func()) {
	form := decisionNone
	if decision != nil {
		form = decision.form
	}
	// 只有普通输入与自定义回答允许打字；其余形态下输入框不该存在。
	typable := form == decisionNone || form == decisionAnswer
	blocked := c.inputBlocked(run, decision != nil) && form != decisionAnswer

	ui.Column(ctx).FillWidth().Gap(10).Padding(0, padding).Children(func() {
		// 卡片底色、描边与阴影随聚焦/决策/拖拽状态平滑过渡：
		// 聚焦时带一层极淡的强调色光晕，让输入区更有“呼吸感”。
		card := ui.Column(ctx).FillWidth().Shrink(0).MinHeight(composerHeight).Radius(composerRadius)
		// 决策区与输入区同属一张卡：把决策的标题与处理中状态
		// 挂在这张卡上，屏幕阅读器与测试都能定位到。
		if decision != nil {
			// 整张卡作为一个分组，名字就是决策标题；
			// 内部的 RoleHeading 仍可见，供阅读顺序使用。
			card.Role(ui.RoleGroup).Label(decision.title).Busy(decision.busy)
			if decision.answered && c.draft != "" {
				// 回答被接受：下一个问题不该看到旧答案。
				c.draft = ""
			}
		}

		// 拖拽：文件悬停时高亮卡片，松开后分派到附件或草稿。
		// 悬在窗口其他位置也算：结果同样进这张卡。
		// 不能落地的形态不高亮：亮着却拒收会误导。
		c.dragOver = false
		if typable && !blocked {
			c.dragOver = windowDrag || card.FileDragOver()
			if dropped := card.DroppedFiles(); len(dropped) > 0 {
				c.acceptDrop(dropped)
			}
		}
		focused := typable && card.FocusWithin()
		card.Background(nrgba(c.cardBackground(theme, decision != nil, focused))).
			Border(1, nrgba(c.cardBorder(theme, decision != nil, focused))).
			// 柔和投影：让输入框从背景里浮起来，而不是贴在上面。
			Shadow(0, 4, 14, 0, nrgba(c.cardShadow(theme, decision != nil, focused)))

		card.Children(func() {
			if decision != nil {
				ui.Column(ctx).FillWidth().Padding(12, sendInset).Gap(8).Children(decision.draw)
			}
			// 多行时让文本区撑高卡片，而不拉伸按钮；单行总高度仍是 60。
			ui.Row(ctx).FillWidth().Padding(12, sendInset).
				AlignItems(ui.Center).Gap(10).Children(func() {
				if !typable {
					// 不允许输入的形态：决策动作占左侧，停止按钮留在右侧，
					// 用户可能不想回答、直接结束本轮。
					if decision != nil && decision.actions != nil {
						ui.Row(ctx).FillWidth().Grow(1).MinWidth(0).
							AlignItems(ui.Center).Gap(8).Children(decision.actions)
					}
					c.stopButton(ctx, theme, run, blocked, onCancel)
					return
				}
				if c.dragOver {
					// 拖拽时用提示占位：明确只接受图片，用户拖其他文件时
					// 不用等松手才知道不行。
					c.dragHint(ctx, theme)
				} else {
					c.input(ctx, theme, run, blocked, decision, onSend, onSteer)
				}
				c.actionButton(ctx, theme, run, blocked, decision, onSend, onSteer, onCancel)
			})
			ui.Column(ctx).FillWidth().Padding(0, sendInset, 0, sendInset).Children(func() {
				c.attachmentChips(ctx, theme)
				onRemove := c.onSteerRemove
				if blocked {
					onRemove = nil
				}
				c.steeringChips(ctx, theme, steering, onRemove)
			})
			for _, draw := range footer {
				draw()
			}
		})
	})
}

func (c *Composer) inputBlocked(run *timeline.Run, interactionPending bool) bool {
	return c.busy() || composerRunBlocked(run, interactionPending) || c.cancelPending(run)
}

// addImages 把图片加入待发送列表，按内容去重。
func (c *Composer) addImages(images []attachment) {
	for _, image := range images {
		if len(image.Data) == 0 {
			continue
		}
		duplicate := false
		for _, existing := range c.attachments {
			if bytes.Equal(existing.Data, image.Data) {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		image.thumbnail = decodeDraftThumb(image.Data)
		image.key = attachmentKey(image.Data)
		c.attachments = append(c.attachments, image)
	}
}

// cardBackground 返回卡片底色；拖拽悬停、决策或聚焦时用 accent 极淡着色。
func (c *Composer) cardBackground(theme Theme, decision, focused bool) color.NRGBA {
	if c.dragOver {
		return blend(theme.SurfaceRaised, theme.AccentSoft, 0.7)
	}
	if decision {
		return blend(theme.SurfaceRaised, theme.AccentSoft, 0.5)
	}
	if focused {
		return blend(theme.SurfaceRaised, theme.AccentSoft, 0.22)
	}
	return theme.SurfaceRaised
}

// cardBorder 返回卡片描边；拖拽悬停、决策或聚焦时用 accent 强调。
func (c *Composer) cardBorder(theme Theme, decision, focused bool) color.NRGBA {
	if c.dragOver {
		return theme.Accent
	}
	if decision {
		return blend(theme.Border, theme.Accent, 0.7)
	}
	if focused {
		return blend(theme.Border, theme.Accent, 0.45)
	}
	return theme.Border
}

// cardShadow 返回卡片投影色；聚焦与决策时带一层极淡的 accent 光晕。
func (c *Composer) cardShadow(theme Theme, decision, focused bool) color.NRGBA {
	if decision || focused || c.dragOver {
		return blend(theme.Shadow, withAlpha(theme.Accent, 0x30), 0.7)
	}
	return theme.Shadow
}

func (c *Composer) attachmentChips(ctx *ui.Context, theme Theme) {
	if len(c.attachments) == 0 {
		return
	}
	ui.Row(ctx).Gap(8).Children(func() {
		for i := range c.attachments {
			c.attachmentChip(ctx, theme, i)
		}
	})
}

func (c *Composer) attachmentChip(ctx *ui.Context, theme Theme, index int) {
	image := c.attachments[index]
	key := image.key
	if key == "" {
		key = image.Name
	}
	chip := ui.Column(ctx).Key(key).Gap(4).Padding(6).Radius(8).
		Background(nrgba(theme.Surface)).AlignItems(ui.Center).Transition(chipTransition)
	chip.Children(func() {
		if !drawThumb(ctx, theme, image.thumbnail, draftThumbSide) {
			ui.Text(ctx, truncateName(image.Name, 12)).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		}
		ui.Row(ctx).Gap(4).AlignItems(ui.Center).Children(func() {
			ui.Text(ctx, truncateName(image.Name, 12)).FontSize(11).TextColor(nrgba(theme.TextFaint))
			quietGlyphAction(ctx, theme, "×", locales.ActionRemoveAttachment(), !c.busy()).OnClick(func() {
				if !c.busy() {
					c.attachments = slices.Delete(c.attachments, index, index+1) // 同时清空切片尾部的附件引用。
				}
			})
		})
	})
}

// truncateName 把过长的文件名截断，保留扩展名。
func truncateName(name string, maxRunes int) string {
	runes := []rune(name)
	if len(runes) <= maxRunes {
		return name
	}
	ext := filepath.Ext(name)
	keep := maxRunes - len([]rune(ext)) - 1
	if keep <= 0 {
		return string(runes[:maxRunes])
	}
	return string(runes[:keep]) + "…" + ext
}

// 运行中提交变成 steering（排队到下一安全边界），否则新建一条消息。
// dragHint 在拖拽悬停时替代输入框：明确只接受图片。
//
// 高度与单行输入框一致，切换时卡片不跳动。
func (c *Composer) dragHint(ctx *ui.Context, theme Theme) {
	ui.Text(ctx, locales.DragHint()).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
		FontSize(bodyFontSize).TextColor(nrgba(theme.Accent))
}

func (c *Composer) input(ctx *ui.Context, theme Theme, run *timeline.Run, blocked bool, decision *decisionView, onSend func(string), onSteer func(string)) {
	msg := locales.In(ctx.Locale())
	placeholder := msg.InputPlaceholder()
	// 只读原因由输入卡统一说明，不在占位符里重复。
	if run.Active() && !blocked {
		placeholder = msg.InputPlaceholderSteering()
	}
	// 等待自定义回答时，这个输入框就是回答框：占位符说明用途，
	// 无障碍描述指向问题本身。
	answering := decision != nil && decision.form == decisionAnswer
	if answering {
		placeholder = msg.InputPlaceholderAnswer()
	}
	// Base 不带默认的最小高度；按实际换行增高，六行后在文本区内滚动。
	//
	// Key 带清空代次：原生输入法提交后，MyGo 的编辑器会把自己当作权威，
	// 外部把 draft 置空会被它覆盖回去。换一个 Key 让它重建，
	// 新编辑器从空值开始。Key 必须在构造前给，不能事后补。
	input := ui.TextAreaBase(ctx.Key(c.clearGeneration), &c.draft).
		Placeholder(placeholder).
		Label(placeholder).
		ReadOnly(blocked).
		Grow(1).
		Lines(1, 6).
		FontSize(bodyFontSize).
		Padding(0, 2).
		FocusRingColor(nrgba(theme.Accent))
	if decision != nil && decision.question != "" {
		// 问题作为无障碍描述：名字仍是占位符，屏幕阅读器会一起读出来。
		// 不用 DescribedBy：它需要一个已渲染的元素，新建会把问题再画一遍。
		input.Description(decision.question)
	}
	if c.focus || (answering && decision.focus) {
		input.Focus()
		c.focus = false
	}
	// 回答已被接受就清空。answered 在卡片还在绘制的那几帧生效；
	// 卡片消失后 pendingClear 兜底，否则旧答案会被当成下一条消息。
	if decision != nil && decision.answered && c.draft != "" {
		c.pendingClear = false
		c.Clear()
	}
	if !blocked {
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods != 0 {
				return false // Shift+Enter 交给编辑器在光标处换行。
			}
			// 输入法优先处理组字按键。提交时读取编辑器里的最新文本，
			// 它可能比下一帧才更新的绑定值更早收到输入法提交的文字。
			if answering && decision.answer != nil {
				if answer := strings.TrimSpace(k.Text()); answer != "" {
					if decision.answer(answer) {
						// 先标记待清空：结果回来成功才真清，失败要留着重试。
						c.pendingClear = true
					}
				}
				return true
			}
			c.submitText(k.Text(), run, onSend, onSteer)
			return true
		})
		// 使用编辑器的粘贴事件，同时接住键盘和系统编辑菜单；
		// 不另绑快捷键，避免与默认粘贴抢占或重复执行。
		svc := ctx.Services()
		input.OnPaste(func(string) bool { return c.pasteImage(svc) })
	}
}

func (c *Composer) pasteImage(svc ui.Services) bool {
	if c.busy() {
		return true
	}
	// MyGo 将系统剪贴板支持的位图格式统一成 PNG。
	data, err := svc.ReadClipboardData(transfer.PNG).Read(transfer.PNG)
	if err != nil {
		return false // 让编辑器在光标/选区处正常粘贴文本。
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return false
	}
	name := locales.ClipboardImageName(strconv.Itoa(cfg.Width), strconv.Itoa(cfg.Height))
	// 剪贴板图片没有原文件，发送时要落盘到会话附件目录。
	c.addImages([]attachment{{Data: data, Name: name, Ext: ".png", pasted: true}})
	return true // 即使是重复图片，也消费粘贴，不额外插入剪贴板中的文本。
}

// 圆形实心按钮：有内容时是品牌色并带投影，空时是极淡的灰。
// 运行中变成停止，用描边样式，避免与发送混淆。
func (c *Composer) actionButton(ctx *ui.Context, theme Theme, run *timeline.Run, blocked bool, decision *decisionView, onSend func(text string), onSteer func(text string), onCancel func()) {
	// 回答模式：按钮是“发送回答”，不是停止或插话。
	// 停止仍然保留：用户可能不想回答、直接结束本轮。
	if decision != nil && decision.form == decisionAnswer {
		c.answerButton(ctx, theme, decision)
		c.stopButton(ctx, theme, run, blocked, onCancel)
		return
	}
	if run.Active() {
		// 运行中且草稿非空：按钮变成“插话”，与停止并排。
		if strings.TrimSpace(c.draft) != "" {
			msg := locales.In(ctx.Locale())
			canSteer := !blocked && onSteer != nil && len(c.attachments) == 0
			steer := ui.Box(ctx).Size(sendSize, sendSize).Radius(sendSize / 2).
				Role(ui.RoleButton).Label(msg.ActionSteer()).Disabled(!canSteer).
				Background(nrgba(theme.Accent))
			if canSteer {
				steer.Cursor(ui.CursorPointer).Tooltip(msg.SteerHint())
			}
			steer.Children(func() {
				ui.Column(ctx).Fill().Center().Children(func() {
					ui.Text(ctx, "↑").Role(ui.RoleNone).FontSize(16).Bold().TextColor(nrgba(theme.Background))
				})
			})
			steer.OnClick(func() { c.submitRun(run, onSend, onSteer) })
		}

		c.stopButton(ctx, theme, run, blocked, onCancel)
		return
	}

	// 按钮底色与箭头色随草稿有无过渡；由 MyGo 的 Transition 驱动，
	// 不手写进度：手写只能靠外部重绘推进，停手就卡在半路。
	filled := strings.TrimSpace(c.draft) != "" || len(c.attachments) > 0
	bg, arrow := theme.Surface, theme.TextFaint
	shadow := withAlpha(theme.Accent, 0)
	if filled {
		bg = theme.Accent
		arrow = theme.Background
		shadow = withAlpha(theme.Accent, 0x50)
	}

	canSend := !blocked && onSend != nil && (strings.TrimSpace(c.draft) != "" || len(c.attachments) != 0)
	btn := ui.Box(ctx).Size(sendSize, sendSize).Radius(sendSize/2).
		Role(ui.RoleButton).Label(locales.ActionSend()).Disabled(!canSend).
		Background(nrgba(bg)).
		Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true, Shadows: true}).
		Shadow(0, 2, 8, 0, nrgba(shadow))
	if canSend {
		btn.Cursor(ui.CursorPointer).Tooltip(locales.EnterHint())
	}
	btn.Children(func() {
		ui.Column(ctx).Fill().Center().Children(func() {
			ui.Text(ctx, "↑").FontSize(16).Bold().TextColor(nrgba(arrow)).
				Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true})
		})
	})
	btn.OnClick(func() {
		if decision != nil && decision.form == decisionAnswer && decision.answer != nil {
			if answer := strings.TrimSpace(c.draft); answer != "" {
				if decision.answer(answer) {
					c.pendingClear = true
				}
			}
			return
		}
		c.submitRun(run, onSend, onSteer)
	})
}

// answerButton 是回答模式下的发送按钮：与普通发送同一套视觉，
// 但提交的是对当前问题的回答。
func (c *Composer) answerButton(ctx *ui.Context, theme Theme, decision *decisionView) {
	filled := strings.TrimSpace(c.draft) != "" && decision.answer != nil
	bg, arrow := theme.Surface, theme.TextFaint
	shadow := withAlpha(theme.Accent, 0)
	if filled {
		bg = theme.Accent
		arrow = theme.Background
		shadow = withAlpha(theme.Accent, 0x50)
	}
	btn := ui.Box(ctx).Size(sendSize, sendSize).Radius(sendSize/2).
		Role(ui.RoleButton).Label(locales.ActionSend()).Disabled(!filled).
		Background(nrgba(bg)).
		Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true, Shadows: true}).
		Shadow(0, 2, 8, 0, nrgba(shadow))
	if filled {
		btn.Cursor(ui.CursorPointer).Tooltip(locales.EnterHint())
	}
	btn.Children(func() {
		ui.Column(ctx).Fill().Center().Children(func() {
			ui.Text(ctx, "↑").FontSize(16).Bold().TextColor(nrgba(arrow)).
				Transition(ui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true})
		})
	})
	btn.OnClick(func() {
		if answer := strings.TrimSpace(c.draft); answer != "" && decision.answer != nil {
			decision.answer(answer)
		}
	})
}

func composerRunBlocked(run *timeline.Run, interactionPending bool) bool {
	return interactionPending || (run.Active() && (!run.CanControl || run.State == protocol.AgentRunCancelling ||
		run.Phase == protocol.AgentRunPhaseGuard || run.Phase == protocol.AgentRunPhaseAsk ||
		// 压缩中不能发消息：Runtime 不接受新输入，但允许取消。
		run.Phase == protocol.AgentRunPhaseCompact || run.Stage == timeline.StageCompact))
}

// canCancelRun 报告停止按钮是否可用。
//
// 等用户确认或回答时也算可取消：用户可能不想回答，直接结束本轮。
// Runtime 的 CancelCurrentRun 不检查交互状态，取消是允许的。
func canCancelRun(run *timeline.Run, blocked bool) bool {
	if !blocked {
		return true
	}
	return run.Active() && run.CanControl
}

func (c *Composer) cancelPending(run *timeline.Run) bool {
	return run.Active() && c.cancellingID != "" && run.ID == c.cancellingID
}

// submitRun dispatches the draft without clearing it. A successful RPC
// completion is the only place that clears the submitted content.
func (c *Composer) submitRun(run *timeline.Run, onSend func(string), onSteer func(string)) {
	c.submitText(c.draft, run, onSend, onSteer)
}

func (c *Composer) submitText(text string, run *timeline.Run, onSend func(string), onSteer func(string)) {
	if c.busy() || composerRunBlocked(run, false) || c.cancelPending(run) {
		return
	}
	if strings.TrimSpace(text) == "" {
		text = ""
	}
	if run.Active() {
		// The steering controller only supports text. Do not silently omit images.
		if onSteer != nil && text != "" && len(c.attachments) == 0 {
			onSteer(text)
		}
		return
	}
	if onSend != nil && (text != "" || len(c.attachments) != 0) {
		onSend(text)
	}
}

func (c *Composer) statusLine(ctx *ui.Context, theme Theme, run *timeline.Run, blocked bool) {
	if run == nil {
		return
	}

	switch run.State {
	case protocol.AgentRunRetrying:
		retryRunStatus(ctx, theme, run)
		return
	case protocol.AgentRunFailed:
		failedRunStatus(ctx, theme, run, blocked, false, nil)
		return
	}

	label := runStatusLabel(locales.In(ctx.Locale()), run)
	if label == "" {
		return
	}

	if run.Active() {
		msg := locales.In(ctx.Locale())
		// 等用户决策不是在后台工作：卡片已明确解释下一步，
		// 这里不再转圈，也不计时（快照只有 phase，实时事件才有 stage）。
		if run.Stage == timeline.StageAsk || run.Stage == timeline.StageGuard ||
			run.Phase == protocol.AgentRunPhaseAsk || run.Phase == protocol.AgentRunPhaseGuard {
			ui.Text(ctx, label).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			return
		}
		// 阶段图形替代通用 spinner：每个阶段有自己的小动画。
		// 趣味文案是主标签之外的补充，随时间轮换，不改变无障碍进度名。
		// 都允许收缩：窄窗口下先把补充文案省略，主标签仍完整可读。
		stage := runStage(run)
		pulse := statusFlavorPulse(ctx, run)
		ui.Row(ctx).Gap(7).AlignItems(ui.Center).FillWidth().Children(func() {
			statusGlyph(ctx, theme, stage, label, pulse)
			// 主标签不再是纯次要灰字：向强调色轻推一点，状态行在余光里能看见。
			ui.Text(ctx, label).FontSize(hintFontSize).
				TextColor(nrgba(blend(theme.TextMuted, theme.Accent, 0.35))).Shrink(0)
			if flavor := statusFlavor(ctx, msg, stage, run); flavor != "" {
				// 文案轮换时用数字滚动（翻牌）过渡：相同的前缀/后缀不动，
				// 只把变化的字符上下滚动，像翻页钟一样换句。
				ui.Text(ctx, "· "+flavor).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint)).
					Shrink(1).MinWidth(0).SingleLine().Ellipsis("…").
					ContentTransition(ui.ContentTransition{Numeric: true, Animation: &ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.EaseOut}})
			}
		})
		return
	}
	ui.Text(ctx, label).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
}

// statusFlavorPulse 返回趣味文案刚换句时的图形脉冲（1→0），
// 并在脉冲期间安排重画，使缩放连续；ReduceMotion、无阶段起点或
// 未知阶段时为 0，不额外排帧。
func statusFlavorPulse(c *ui.Context, run *timeline.Run) float32 {
	if run == nil || run.StageStartedAt.IsZero() || c.Preferences().ReduceMotion {
		return 0
	}
	if stageFlavors(locales.In(c.Locale()), run.Stage)[0] == "" {
		return 0
	}
	elapsed := c.Now().Sub(run.StageStartedAt)
	if elapsed < 0 {
		return 0
	}
	into := elapsed % statusFlavorEvery
	if into >= statusFlavorPulseTime {
		return 0
	}
	// 刚换句：先满后衰，给换句一个可感知但克制的微动。
	p := 1 - float32(into)/float32(statusFlavorPulseTime)
	c.After(30 * time.Millisecond)
	return p * p
}

// runStatusLabel 把 run 状态翻译成一句话。
func runStatusLabel(msg locales.Messages, run *timeline.Run) string {
	if run == nil {
		return ""
	}
	switch run.State {
	case protocol.AgentRunRetrying:
		if run.Attempt > 0 {
			return msg.RunRetrying(strconv.Itoa(run.Attempt))
		}
		return msg.RunRetryingShort()
	case protocol.AgentRunCancelling:
		return msg.RunCancelling()
	case protocol.AgentRunFailed:
		return msg.RunFailed()
	case protocol.AgentRunCancelled:
		return msg.RunCancelled()
	case protocol.AgentRunDone:
		return ""
	}
	if !run.Active() {
		return ""
	}
	label := stageLabel(run.Stage, run.Phase)
	if run.ElapsedMs > 0 {
		label += " · " + formatDuration(msg, time.Duration(run.ElapsedMs)*time.Millisecond)
	}
	return label
}

// stageLabel uses observed events first; snapshots may only have a protocol phase.
func stageLabel(stage timeline.Stage, phase protocol.AgentRunPhase) string {
	switch stage {
	case timeline.StageWaitingModel:
		return locales.PhasePreparingReply()
	case timeline.StageReasoning:
		return locales.PhaseThinking()
	case timeline.StageReplying:
		return locales.PhaseWritingReply()
	case timeline.StageTool:
		return locales.PhaseExecuting()
	case timeline.StageWaitingAfterTool:
		return locales.PhaseAfterTool()
	case timeline.StageGuard:
		return locales.ToolGuardWaiting()
	case timeline.StageAsk:
		return locales.PhaseWaitingAsk()
	case timeline.StageCompact:
		return locales.PhaseCompacting()
	case timeline.StageSkill:
		return locales.PhaseLoadingSkill()
	case timeline.StageRetrying:
		return locales.RunRetryingShort()
	case timeline.StageCancelling:
		return locales.RunCancelling()
	}
	return phaseLabel(phase)
}

// phaseLabel 把 run phase 翻译成用户能懂的动作描述。
func phaseLabel(phase protocol.AgentRunPhase) string {
	switch phase {
	case protocol.AgentRunPhaseModel:
		return locales.PhasePreparingReply()
	case protocol.AgentRunPhaseTool:
		return locales.PhaseExecuting()
	case protocol.AgentRunPhaseGuard:
		return locales.ToolGuardWaiting()
	case protocol.AgentRunPhaseAsk:
		return locales.PhaseWaitingAsk()
	case protocol.AgentRunPhaseCompact:
		return locales.PhaseCompacting()
	case protocol.AgentRunPhaseSkill:
		return locales.PhaseLoadingSkill()
	}
	return locales.PhaseRunning()
}

// formatDuration 把时长写成当前语言的说法。
//
// 与工具耗时、思考耗时共用 formatElapsed，避免同一个 App 里出现两种时长写法。
func formatDuration(msg locales.Messages, d time.Duration) string {
	return formatElapsed(msg, d)
}

// stopButton 是运行中的停止按钮。
//
// 单独抽出来：输入形态和决策形态都要它，后者没有输入框，
// 但用户仍可能不想回答、直接结束本轮。
func (c *Composer) stopButton(ctx *ui.Context, theme Theme, run *timeline.Run, blocked bool, onCancel func()) {
	enabled := canCancelRun(run, blocked) && onCancel != nil
	btn := ui.Box(ctx).Size(sendSize, sendSize).Radius(sendSize/2).
		Role(ui.RoleButton).Label(locales.ActionStop()).Disabled(!enabled).
		Background(nrgba(theme.Surface)).
		Border(1, nrgba(theme.BorderStrong))
	btn.Children(func() {
		ui.Column(ctx).Fill().Center().Children(func() {
			// 内嵌方块表示停止，比文字更克制。
			ui.Box(ctx).Size(10, 10).Radius(2).Background(nrgba(theme.TextMuted))
		})
	})
	actionCursor(btn, enabled).OnClick(onCancel)
}
