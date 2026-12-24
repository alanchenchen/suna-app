package ui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// Screen 是主窗口的根视图。
//
// 它是 App 状态的纯函数：每次重绘都从 App 读取当前状态重建元素。
// 只持有纯 UI 状态（草稿、宠物相位、侧边栏展开、错误提示）。
type Screen struct {
	app   *app.App
	theme Theme
	pet   *Pet
	// celebratedRun 记录已经庆祝过的 run ID：run 停在 done 时只庆祝一次。
	celebratedRun string
	// doneRun/doneAt 记录完成收尾状态行：完成后短暂显示“茶泡好了”，每个 run 一次。
	doneRun string
	doneAt  time.Time
	// activeRun 记录实时观察到处于活动状态的最后一个 run：只有亲眼看到它跑完
	// 才播放收尾状态行，切回已完成的旧会话不重放。
	activeRun string
	tl        *TimelineView
	card      *InteractionView
	status    *StatusScreen
	composer  *Composer
	updater   *Updater
	// sidebarOpen 是目标状态；sidebarExtent 是侧栏动画中的视觉宽度。
	// sidebarLayout 是目标的固定占位；正文只在开合切换的那一帧重排一次，
	// 动画期间不再逐帧改宽度（否则长思考展开时每帧重排整段列表）。
	sidebarOpen   bool
	sidebarExtent float32
	sidebarLayout float32
	// toast 是短暂提示（提交失败、操作错误）。
	toast string
	// 新会话的本地草稿选项，不修改 Runtime 的全局默认值。
	newChatCWD      string
	newChatModelRef string
	// renamingID 是正在重命名的会话 ID；空表示没有。
	renamingID string
	// renameDraft 是重命名输入框的草稿。
	renameDraft string
	// renameFocus 表示重命名输入框应获得焦点。
	renameFocus bool
	// chatScroll 是当前会话的滚动状态。
	chatScroll  chatScroll
	chatConfirm chatConfirmation
	// sessionGroupMode 是侧栏的排列方式，只在本次运行内有效。
	sessionGroupMode sessionGroupMode
	// windowDragOver 表示有文件悬在窗口任意位置：输入卡据此高亮，
	// 因为无论落在哪里，结果都进输入卡。
	windowDragOver bool
}

func NewScreen(a *app.App, theme Theme) *Screen {
	composer := NewComposer()
	screen := &Screen{
		app:      a,
		theme:    theme,
		pet:      NewPet(petSize),
		tl:       NewTimelineView(),
		card:     &InteractionView{},
		status:   NewStatusScreen(a),
		composer: composer,
		updater:  NewUpdater(a.RuntimeNeedsCompanion, a.PairedRuntimeTag),
	}
	composer.onResume = screen.resumeRun
	composer.onSteerRemove = screen.removeSteering
	screen.tl.SetTheme(theme)
	// Markdown 链接与图片的相对路径按当前会话的工作目录解析。
	// 预览状态（未连接 Runtime）没有会话，返回空即不解析相对路径。
	screen.tl.SetCWD(func() string {
		if sessions := a.Sessions(); sessions != nil {
			if current := sessions.Current(); current != nil {
				return current.CWD
			}
		}
		return ""
	})
	return screen
}

func (s *Screen) SetTheme(theme Theme) {
	s.theme = theme
	s.status.theme = theme
	s.tl.SetTheme(theme)
}

func (s *Screen) View(c *ui.Context) {
	s.composer.finishAction()
	// 把 App 配色映射到 MyGo 控件主题：按钮、输入框、滚动条都读它。
	c.SetTheme(mygoTheme(s.theme))
	s.tl.viewer.collect()

	// 托管更新期间不受理新的聊天操作；保留当前对话和草稿。
	if s.app.Starting() || s.app.Status() != app.StatusReady || s.status.runtimeUpdateInProgress() {
		s.tl.viewer.close()
		if s.tl.historySource != nil {
			s.tl.resetHistory()
			// List 的 Key 闭包也引用上一次绘制的历史。
			s.chatScroll = chatScroll{}
		}
		ui.Column(c).Fill().Background(nrgba(s.theme.Background)).Children(func() {
			// 隐藏原生标题栏时，状态页也需要保留红绿灯的空间和拖动区。
			if bar := c.TitleBar(); bar.Height > 0 {
				ui.Box(c).FillWidth().Height(bar.Height).Shrink(0).DragWindow()
			}
			s.status.View(c, s.theme)
			// 不兼容页是阻塞状态：即使主窗口收起过提示，这里也必须显示，
			// 否则用户看不到恢复路径。
			if !s.app.Starting() && !s.status.runtimeUpdateInProgress() && s.app.Status() == app.StatusIncompatible {
				UpdateBanner(c, s.theme, s.updater, s.installUpdate)
			}
		})
		return
	}

	s.advancePet(c)
	// 被 Runtime 退回的运行中消息回到草稿：只有视图知道当前草稿，
	// 合并规则属于展示层，timeline 只负责暂存。
	// 新建草稿时不属于它，不能把上一个会话的退回内容写进去；但仍要取走，
	// 否则会一直积在 timeline 里。
	if tl := s.app.Timeline(); tl != nil {
		returned := tl.TakeReturnedSteering()
		if !s.composer.stagedChat {
			s.composer.restoreReturned(returned)
		}
	}
	if s.composer.stagedChat || s.chatScroll.sessionID != s.app.CurrentSessionID() {
		s.tl.viewer.close()
	}
	// 清空后可能直接进入空稿，没有下一次列表构建来释放旧历史。
	if s.chatScroll.sessionID != s.app.CurrentSessionID() {
		s.tl.resetHistory()
		// 带上 FollowEnd：空值会让新会话停在顶部，用户以为消息没加载。
		s.chatScroll = chatScroll{list: ui.ListState{FollowEnd: true}}
	}
	theme := s.theme
	root := ui.Column(c).Fill().Background(nrgba(theme.Background))
	// 整个窗口都是拖放目标：输入卡优先接住（图片进附件），
	// 其余区域落到这里，把非图片文件转成路径文本。
	s.windowDrop(root)
	root.Children(func() {
		s.titleBar(c, theme)
		// 更新提示条：只在有可用更新或下载中时出现；用户收起后不再显示。
		if s.updater.State() != UpdateIdle && s.updater.State() != UpdateChecking && !s.updater.Dismissed() {
			ui.Column(c).FillWidth().Padding(8, 16).Children(func() {
				UpdateBanner(c, theme, s.updater, s.installUpdate)
			})
		}
		// AlignItems(Stretch) 让 body 填满 Row 的高度：
		// Row 默认按子元素最高者定高，body 的 Fill 拿不到剩余高度，
		// 内部的“内容贴底” Spacer 就会失效。
		layout := ui.Row(c).Fill().Grow(1).AlignItems(ui.Stretch)
		sessions := s.app.Sessions()
		available := sessions != nil && sessions.Count() > 1
		s.sidebarExtent = s.sidebarAnimation(c, layout, available)
		// 侧栏占位在开合切换的那一帧就切到目标值：打开时正文立即收窄，
		// 侧栏滑出填满左侧；关闭时正文立即恢复全宽，侧栏在它上面收走后露出。
		// 不在动画结束后才回收，否则关闭后正文会延迟 160ms 才跳宽。
		s.sidebarLayout = 0
		if available && s.sidebarOpen {
			s.sidebarLayout = s.sidebarTargetWidth(c)
		}
		layout.Children(func() {
			if s.sidebarExtent > 0 {
				s.sidebar(c, theme, sessions)
			}
			s.body(c, theme)
		})
	})
	s.toastView(c, theme)
	s.confirmChatAction(c, theme)
	s.tl.viewer.view(c, theme)
}

// 只为实际变化的表情安排帧；隐藏或不在前台时不主动重绘。
func (s *Screen) advancePet(c *ui.Context) {
	s.syncPet()

	if c.Preferences().ReduceMotion || c.WindowHidden() || !c.WindowActive() {
		s.pet.blink = 0
		return
	}
	s.pet.Advance(c.Now())
	if delay := s.pet.nextFrame(c.Now()); delay > 0 {
		c.After(delay)
	}
}

// syncPet 把当前显示的内容映射成表情。
//
// 必须看当前显示的是哪个会话：空草稿时时间线里还留着上一个会话的 run，
// 直接读它会让空会话的大宠物显示「运行中」，和用户看到的空页面矛盾。
func (s *Screen) syncPet() {
	run := s.app.Timeline().Run()
	if run != nil && run.Active() {
		s.activeRun = run.ID
	}
	state, celebrated := petStateFor(s.composer.stagedChat, s.pet.State(), s.celebratedRun, run)
	s.celebratedRun = celebrated
	s.pet.SetState(state)
}

// petStateFor 把当前显示状态与 run 映射成表情，返回新表情与已庆祝的 run ID。
//
// 纯函数，便于直接验证规则，不需要完整 App。
//   - staged：空草稿没有会话，也没有进行中的工作；
//   - current 为 PetHappy 时不覆盖：庆祝由宠物自己计时结束，
//     否则下一帧就改回 Idle，弹跳永远看不到；
//   - done 只庆祝一次：run 会一直停在 done，每帧重置 Happy 会无限弹跳。
func petStateFor(staged bool, current PetState, celebratedRun string, run *timeline.Run) (PetState, string) {
	if staged {
		return PetIdle, celebratedRun
	}
	if current == PetHappy {
		return PetHappy, celebratedRun
	}
	switch {
	case run == nil:
		return PetIdle, celebratedRun
	case run.State == protocol.AgentRunDone:
		if celebratedRun != run.ID {
			return PetHappy, run.ID
		}
		return PetIdle, celebratedRun
	case run.Active() && (run.Stage == timeline.StageReasoning || run.Stage == timeline.StageWaitingModel):
		return PetThinking, celebratedRun
	case run.Active():
		return PetWorking, celebratedRun
	}
	return PetIdle, celebratedRun
}

// titleBar 将原生窗口控件、会话和设置操作放在同一行。
func (s *Screen) titleBar(c *ui.Context, theme Theme) {
	bar := c.TitleBar()
	// 内容要对齐原生控件的中心，不是对齐整行，也不是对齐控件下边缘。
	//
	// bar.Height 是控件所在那条带的高度，控件中心在它的中点；
	// bar.Bottom 只是控件下边缘，用它算会把内容顶得太高。
	// 带比设计高度矮时，用底部内边距把内容压回带内，中心自然对齐。
	height := max(titleBarHeight, bar.Height)
	var bottomPad float32
	if bar.Height > 0 && bar.Height < height {
		bottomPad = height - bar.Height
	}
	ui.Row(c).FillWidth().Height(height).Shrink(0).
		Padding(0, bar.Right+16, bottomPad, bar.Left+16).DragWindow().
		AlignItems(ui.Center).Gap(10).
		BorderWidth(0, 0, 1, 0).BorderColor(nrgba(theme.Border)).Children(func() {
		msg := locales.In(c.Locale())
		// 开关固定在左侧、紧邻会话栏，折叠不用移到窗口另一端。
		if sessions := s.app.Sessions(); sessions != nil && sessions.Count() > 1 {
			button := windowIconAction(c, theme, msg.ActionSessions(), windowSidebarIcon, s.sidebarOpen).
				Role(ui.RoleDisclosure).Expanded(s.sidebarOpen)
			if button.Clicked() {
				s.sidebarOpen = !s.sidebarOpen
				c.Invalidate()
			}
		}
		// 空状态已有大宠物；已附着会话在同一行显示标志和工作目录。
		if !s.composer.stagedChat && s.app.CurrentSessionID() != "" {
			s.pet.SetSize(26)
			s.pet.View(c, theme)
			s.pet.SetSize(petSize)
			s.currentFolder(c, theme)
		}
		ui.Spacer(c).Grow(1)
		if windowIconAction(c, theme, msg.ActionSettings(), windowSettingsIcon, false).Clicked() {
			openSettings()
		}
	})
}

// modelButton 显示当前会话的权威模型，或尚未发送的草稿选择。
func (s *Screen) modelButton(c *ui.Context, theme Theme) {
	a, composer := s.app, s.composer
	config := a.Config()
	var models []protocol.ConfigModel
	var defaultRef string
	if config != nil {
		models, defaultRef = config.Models, config.ActiveModel
	}

	id := a.CurrentSessionID()
	draft := composer.stagedChat || id == ""
	current := ""
	canSwitch := a.CanSwitchSessionModel(id)
	if draft {
		canSwitch = a.SupportsSessionModelSwitch()
		switch {
		case s.newChatModelRef != "":
			current = s.newChatModelRef
		case composer.createdSessionID != "":
			// 首次发送失败后，重试复用已建会话；不再跟随全局默认值。
			if sessions := a.Sessions(); sessions != nil {
				info, _ := sessions.Lookup(composer.createdSessionID)
				current = info.ModelRef
			}
		default:
			current = defaultRef
		}
	} else if sessions := a.Sessions(); sessions != nil {
		if snapshot := sessions.Current(); snapshot != nil {
			current = snapshot.ModelRef
		}
	}

	if len(models) == 0 && current == "" && draft {
		if quietTextAction(c, theme, locales.ModelAdd(), !composer.busy()).Clicked() {
			openModelWizard(a)
		}
		return
	}

	msg := locales.In(c.Locale())
	label := shortModelRef(current)
	if label == "" {
		label = msg.ModelPickModel()
	}
	value, tooltip, reasoning := label, msg.ModelPickerLabel(label), ""
	if current != "" {
		tooltip = msg.ModelPickerLabel(current)
		// 显示共享配置，不代表这一次模型请求实际采用的思考量。
		if model, ok := app.ModelByRef(config, current); ok {
			full, badge := reasoningPresentation(msg, model.Protocol, model.Reasoning)
			reasoning = full
			tooltip += " · " + full
			if badge != "" {
				// 后缀与名称用同一省略行，窄窗优先保留模型名。
				value += " · " + badge
			}
		}
	}
	// 新会话也直接选中默认模型：单独列一项「默认」让人以为是第三种选择，
	// 而默认只是一个已有模型。
	button := dropdownAction(c, theme, value, !composer.busy() && canSwitch, theme.TextMuted).MaxWidthPercent(50).
		Label(label).Description(reasoning).Tooltip(tooltip)
	button.PopoverMenuButton(func(m *ui.Menu) {
		for _, model := range models {
			ref := model.Ref()
			selected := ref == current
			// 单选标记在浅色主题下只有 4px 圆点，选中与否几乎看不出。
			// 改用对勾（描边更重），provider 降为副标题。
			entry := m.Item(shortModelRef(ref)).ID(ref).Subtitle(model.Provider).Checked(selected)
			if entry.Chosen() {
				s.switchModel(ref)
			}
		}
		if len(models) != 0 {
			m.Separator()
		}
		if m.Item(locales.ModelAdd()).Chosen() {
			openModelWizard(a)
		}
	})
}

// switchModel 只变更本地草稿或当前会话，不写全局配置。
func (s *Screen) switchModel(ref string) {
	a, c := s.app, s.composer
	if c.busy() || a.Status() != app.StatusReady || !a.SupportsSessionModelSwitch() {
		return
	}
	id := a.CurrentSessionID()
	if c.stagedChat || id == "" {
		c.stagedChat = true
		s.newChatModelRef = ref
		a.NotifyChange()
		return
	}
	if ref == "" || !a.CanSwitchSessionModel(id) {
		return
	}
	c.startAction(a.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		if err := a.SwitchSessionModel(ctx.ctx, id, ref); err != nil {
			return func() { s.showToast(locales.ErrorSwitchModel() + err.Error()) }
		}
		return func() {}
	})
}

// shortModelRef 把 "provider/model" 截成只显示模型名。
func shortModelRef(ref string) string {
	if _, model, ok := strings.Cut(ref, "/"); ok {
		return model
	}
	return ref
}

func (s *Screen) body(c *ui.Context, theme Theme) {
	tl := s.app.Timeline()
	tail := s.liveTail(theme)

	ui.Column(c).Grow(1).MinWidth(0).FillHeight().Padding(0, 0, 0, s.sidebarLayout).Children(func() {
		if s.composer.stagedChat || (!tl.HasEntries() && (tl.Run() == nil || !tl.Run().Active()) && tl.Interaction() == nil && s.app.CurrentSessionID() == "") {
			if !s.composer.stagedChat && s.tl.historySource != nil {
				s.tl.resetHistory()
				s.chatScroll = chatScroll{}
			}
			s.emptyState(c, theme)
			return
		}
		padding := s.contentPadding(c)
		width, _ := c.Size()
		s.chatScroll.view(c, theme, padding, width-s.sidebarLayout, s.app.CurrentSessionID(), s.tl, tl, tail)
		ui.Column(c).FillWidth().Shrink(0).Padding(4, 0, 16, 0).Children(func() {
			s.composerDock(c, theme, false, padding)
		})
	})
}

func (s *Screen) contentPadding(c *ui.Context) float32 {
	width, _ := c.Size()
	limit := contentMaxWidth
	if s.wideLayout(c) {
		limit = contentMaxWidthWide
	}
	return max(16, (width-s.sidebarLayout-limit)/2)
}

// wideLayout 报告是否用大窗布局。
//
// 只看窗口宽度，不看屏幕：用户把窗口拉宽就说明想要更多内容，
// 而不是想看到更多空白。
func (s *Screen) wideLayout(c *ui.Context) bool {
	width, _ := c.Size()
	return width >= wideWindowWidth
}

func (s *Screen) sidebarTargetWidth(c *ui.Context) float32 {
	if s.wideLayout(c) {
		return sidebarWidthWide
	}
	return sidebarWidth
}

// 不用 Center：它让子元素按内容宽度布局，输入框撑不开。
// 用上下 Spacer 推中，左右 padding 限制阅读宽度。
func (s *Screen) emptyState(c *ui.Context, theme Theme) {
	padding := s.contentPadding(c)
	// 没有模型时直接换成配置引导：没模型什么都做不了，
	// 先给宠物和输入框只会让用户白费一次输入。
	// 这个分支必须在 Spacer 之前：否则上下两个 Grow 会平分空间，
	// 把内容推到下半部。
	if s.needsModelSetup() {
		// 宠物与引导作为一个整体垂直居中。
		ui.Column(c).Fill().Padding(0, padding).Center().Children(func() {
			ui.Column(c).AlignItems(ui.Center).Gap(24).Children(func() {
				s.petHalo(c, theme)
				s.modelSetup(c, theme)
			})
		})
		return
	}
	ui.Column(c).Fill().Grow(1).Padding(0, padding).Children(func() {
		// 上下等分：让宠物与输入区这个组合整体居中，
		// 而不是把内容推得太靠上、下方留一大片白。
		ui.Spacer(c).Grow(1)

		ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(20).Children(func() {
			s.petHalo(c, theme)
			ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Text(c, locales.EmptyPrompt()).FontSize(20).
					TextColor(nrgba(theme.Text)).TextAlign(ui.Center)
				// 副标题给第一次打开的人一句具体的下一步，而不是只有一句问候。
				ui.Text(c, locales.EmptySubtitle()).FontSize(metaFontSize).
					TextColor(nrgba(theme.TextFaint)).TextAlign(ui.Center)
			})
		})

		ui.Spacer(c).Height(24)

		// 输入区与操作区作为一个整体：它们之间不参与留白分配，
		// 否则 Grow 会把两者拉开，视觉上显得空。
		ui.Column(c).FillWidth().Gap(14).Children(func() {
			s.composerDock(c, theme, true, 0)
			if s.composer.stagedChat || s.app.CurrentSessionID() == "" {
				ui.Column(c).FillWidth().AlignItems(ui.Center).Gap(12).Children(func() {
					s.cwdPicker(c, theme)
					s.suggestions(c, theme)
				})
			}
		})

		ui.Spacer(c).Grow(1)
	})
}

// petHalo 在宠物背后画一层极淡的光晕：让宠物成为画面的视觉中心，
// 而不是一个悬在白底上的色块。光晕独立绘制，不改变宠物的布局尺寸。
func (s *Screen) petHalo(c *ui.Context, theme Theme) {
	petHaloView(c, theme, s.pet)
}

// petHaloView 是 petHalo 的通用形式，状态页也复用同一个视觉。
func petHaloView(c *ui.Context, theme Theme, pet *Pet) {
	ui.Box(c).Size(petSizeEmpty, petSizeEmpty).Shrink(0).Children(func() {
		ui.Box(c).Role(ui.RoleNone).Absolute().Left(-110).Top(-110).Right(-110).Bottom(-110).
			RadialGradient(ui.RadialGradient{Radius: 150, Stops: []ui.GradientStop{
				{Color: nrgba(withAlpha(theme.Accent, 0x2E)), At: 0},
				{Color: nrgba(withAlpha(theme.Accent, 0x14)), At: 0.42},
				{Color: nrgba(withAlpha(theme.Accent, 0x00)), At: 1},
			}})
		pet.SetSize(petSizeEmpty)
		pet.View(c, theme)
		pet.SetSize(petSize)
	})
}

// 默认用户目录；点“选择…”打开系统文件夹选择器。
// 这里选的值就是首条消息创建会话时用的 cwd。
func (s *Screen) cwdPicker(c *ui.Context, theme Theme) {
	path := s.newChatCWD
	if path == "" {
		path = defaultCWD()
	}
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.CwdLabel()).FontSize(hintFontSize).
			TextColor(nrgba(theme.TextFaint))
		ui.Text(c, displayCWD(path)).FontSize(hintFontSize).
			TextColor(nrgba(theme.TextMuted))
		if s.composer.busy() || s.composer.createdSessionID != "" {
			return
		}
		ui.Text(c, "·").FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		if quietTextAction(c, theme, locales.CwdPick(), true).Clicked() {
			if chosen := pickDirectory(locales.CwdPickTitle(), path); chosen != "" {
				s.newChatCWD = chosen
				s.app.NotifyChange()
			}
		}
	})
}

// 点击只填入输入框，不自动发送：示例是“帮我想开头”的脚手架，
// 用户通常要改一改再发，直接发送会让人来不及反应。
func (s *Screen) suggestions(c *ui.Context, theme Theme) {
	items := []struct {
		icon *ui.SVG
		text string
	}{
		{windowFolderIcon, locales.SuggestionProject()},
		{windowSettingsIcon, locales.SuggestionCode()},
		{windowSidebarIcon, locales.SuggestionNotes()},
	}
	ui.Row(c).FillWidth().Justify(ui.Center).Gap(8).Children(func() {
		for _, item := range items {
			text := item.text
			chip := actionCursor(ui.ButtonBase(c).Label(text).Disabled(s.composer.busy()), !s.composer.busy()).
				AlignItems(ui.Center).Gap(6).Padding(7, 12).Radius(14).
				Background(nrgba(theme.Surface)).Border(1, nrgba(withAlpha(theme.Border, 0xB0))).
				Transition(hoverColorTransition)
			chip.Children(func() {
				ui.Icon(c, item.icon).Role(ui.RoleNone).Size(13, 13).Shrink(0).TextColor(nrgba(theme.TextMuted))
				ui.Text(c, text).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			})
			if chip.Clicked() && !s.composer.busy() {
				s.composer.draft = text
				s.composer.focus = true
				s.app.NotifyChange()
			}
		}
	})
}

// interaction 已并入输入卡（composerDock），不再单独绘制。

func (s *Screen) toastView(c *ui.Context, theme Theme) {
	if s.toast != "" {
		c.AddToast(ui.Toast{ID: "chat-action", Title: s.toast, Type: "error"})
		s.toast = ""
	}
	topToasts(c, theme, max(titleBarHeight, c.TitleBar().Height)+8)
}

// showToast 显示一条短暂提示。
func (s *Screen) showToast(message string) {
	s.toast = message
	s.app.NotifyChange()
}

// submit sends the current draft. The worker owns only the captured input;
// the view clears it only after Runtime accepts the message.
func (s *Screen) submit(text string) {
	a, c := s.app, s.composer
	// 正在等回答时，输入框里的内容就是回答，不是新消息。
	// 走与卡片按钮同一条路径（s.reply），让卡片自己显示处理中与失败；
	// 回答成功后清空输入框，但保留草稿以备重试。
	if pending := a.Timeline().Interaction(); pending != nil && pending.Kind == protocol.RunWaitingAsk &&
		pending.AllowCustom && pending.CanReply {
		if answer := strings.TrimSpace(text); answer != "" {
			if result := s.reply(pending, "", answer); result != nil {
				// 回答已发出：立即清空输入框，不等回复结果。
				// 失败时卡片会显示错误，用户重新输入即可；
				// 留着旧答案反而会被当成下一条消息。
				c.Clear()
				go func() {
					<-result
					a.NotifyChange()
				}()
			}
		}
		return
	}
	images := c.Attachments()
	if c.busy() || s.updater.blocksNewWork() || a.Status() != app.StatusReady || (text == "" && len(images) == 0) {
		return
	}
	priorID, tl := a.CurrentSessionID(), a.Timeline()
	staged := c.stagedChat || priorID == ""
	if !c.stagedChat && (tl.Run().Active() || tl.Interaction() != nil || compactBlocking(tl.Compact()) || s.resumePending()) {
		return
	}
	// 只有拖拽的图片需要 image_path 能力：粘贴的图片落到附件目录，
	// 走 attachment 引用，不依赖本地路径能力。
	if needsImagePath(images) && !supportsImagePath(a.Hello()) {
		s.showToast(locales.ErrorSend() + "image_path")
		return
	}
	if needsImageAttachment(images) && !supportsImageAttachment(a.Hello()) {
		s.showToast(locales.ErrorImageUnsupported() + "image_attachment")
		return
	}
	if name, over := imageOverLimit(a.Hello(), images); over {
		s.showToast(locales.ErrorImageTooLarge() + name)
		return
	}

	cwd, createdID := s.newChatCWD, c.createdSessionID
	modelRef := ""
	if staged {
		modelRef = s.newChatModelRef
	}
	c.stagedChat = staged
	c.startAction(a.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()

		targetID := priorID
		fail := func(message string) func() {
			// 先保留部分创建的 ID，重试只附着同一会话并重新确认模型。
			// 不删除它：发送请求可能已受理，或者别的客户端已经在使用。
			if staged && priorID != "" && targetID != priorID && a.CurrentSessionID() == targetID {
				restoreCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				defer cancel()
				_ = a.SwitchChat(restoreCtx, priorID)
			}
			return func() {
				c.createdSessionID = createdID
				s.showToast(message)
			}
		}
		if staged {
			var err error
			createdID, err = a.PrepareDraftChat(ctx.ctx, priorID, createdID, cwd, modelRef)
			targetID = createdID
			if err != nil {
				if targetID == "" {
					return fail(locales.ErrorCreateSession() + err.Error())
				}
				if modelRef != "" && a.CurrentSessionID() == targetID {
					return fail(locales.ErrorSwitchModel() + err.Error())
				}
				return fail(locales.ErrorSend() + err.Error())
			}
		}

		// 只给粘贴的图片落盘：拖拽的图片还在原处，引用原路径即可。
		// 与 TUI 一致，避免把用户自己的文件复制一份到附件目录。
		resolved := make([]attachment, 0, len(images))
		for _, image := range images {
			if image.fromFile() {
				// 发送前确认原文件仍在：期间可能被移动或删除。
				if _, err := os.Stat(image.Path); err != nil {
					return fail(locales.ErrorImageMissing() + image.Name)
				}
				resolved = append(resolved, image)
				continue
			}
			path, err := saveImage(targetID, image.Data, image.Ext)
			if err != nil {
				return fail(locales.ErrorSaveImage() + err.Error())
			}
			image.Path = path
			// 摘要里只保留文件名，而 Runtime 的 attachment 摘要只带 name。
			// 用磁盘上的文件名（内容哈希）作为 name，切回会话时才能拼回附件目录预览。
			// 与 TUI 一致：savePastedImage 返回的 name 就是哈希文件名。
			image.Name = filepath.Base(path)
			resolved = append(resolved, image)
		}
		if err := a.SendChatMessage(ctx.ctx, targetID, modelRef, newClientMsgID(), messageParts(text, resolved)); err != nil {
			return fail(locales.ErrorSend() + err.Error())
		}
		s.autoTitle(text)
		return func() {
			c.Clear()
			c.stagedChat = false
			c.createdSessionID = ""
			c.focus = true
			s.newChatCWD, s.newChatModelRef = "", ""
			// 用户上滚后发消息，视口仍停在原处，看不到自己刚发的那条。
			// 发送成功就回到末尾并恢复跟随，和切会话的行为一致。
			s.chatScroll.resumeAtEnd()
		}
	})
}

// cancel 取消当前 run。
func (s *Screen) cancel() {
	run, control := s.composerRunAction()
	if run == nil {
		return
	}
	c := s.composer
	c.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		// 用调用方已经选好的 run：压缩不属于 composerRunTarget 的路径，
		// 这里再查一次会得到 nil，取消永远不会发生。
		latest, current := s.app.Timeline().Run(), s.app.Control()
		accepted := current == control && latest != nil && latest.ID == run.ID && control.Cancel(ctx.ctx, run.ID) == nil
		return func() {
			if accepted {
				c.cancellingID = run.ID
			}
		}
	})
}

// reply 只回复用户看到的那张卡。绝不把迟到的动作转发到新的交互或连接。
func (s *Screen) reply(shown *timeline.Interaction, decision, answer string) <-chan error {
	a := s.app
	tl, control, sessionID := a.Timeline(), a.Control(), a.CurrentSessionID()
	if shown == nil || control == nil || sessionID == "" || s.composer.stagedChat || s.composer.busy() {
		return nil
	}
	matches := func() bool {
		return a.Status() == app.StatusReady && a.Control() == control && a.Timeline() == tl &&
			a.CurrentSessionID() == sessionID && tl.Interaction() == shown
	}
	if !matches() || !validInteractionReply(shown, decision, answer) {
		return nil
	}
	// Worker 只发送请求并交付结果，决策卡在下一帧消费；不在后台写 UI 状态。
	result := make(chan error, 1)
	go func() {
		var err error
		if !matches() {
			err = context.Canceled
		} else {
			ctx := contextWithTimeout()
			defer ctx.cancel()
			if shown.Kind == protocol.RunWaitingGuard {
				err = control.ReplyGuard(ctx.ctx, shown.ID, decision)
			} else {
				err = control.ReplyAsk(ctx.ctx, shown.ID, answer)
			}
		}
		result <- err
		a.NotifyChange()
	}()
	return result
}

// newChat opens a local draft without detaching or creating a session.
func (s *Screen) newChat() {
	c := s.composer
	if c.busy() || s.app.Starting() || s.status.runtimeUpdateInProgress() || s.app.Status() != app.StatusReady {
		return
	}
	if !c.stagedChat {
		if id := s.app.CurrentSessionID(); id != "" {
			c.rememberDraft(id)
			c.Clear()
			s.newChatCWD, s.newChatModelRef = "", ""
		}
		if draft := c.parkedChat; draft != nil {
			c.draft, c.attachments = draft.text, draft.images
			s.newChatCWD, s.newChatModelRef, c.createdSessionID = draft.cwd, draft.modelRef, draft.sessionID
			c.parkedChat = nil
		}
		c.stagedChat = true
	}
	c.focus = true
	s.app.NotifyChange()
}

// clearChat requests confirmation; it never deletes immediately.
func (s *Screen) clearChat() { s.requestChatConfirmation(true, s.app.CurrentSessionID()) }

// switchChat changes the visible draft only after the target is attached.
func (s *Screen) switchChat(id string) {
	a, c := s.app, s.composer
	if c.busy() || a.Status() != app.StatusReady || id == "" {
		return
	}
	priorID := a.CurrentSessionID()
	if id == priorID && !c.stagedChat {
		return
	}
	apply := func() {
		if c.stagedChat || priorID == "" {
			if c.draft != "" || len(c.attachments) > 0 || s.newChatCWD != "" || s.newChatModelRef != "" || c.createdSessionID != "" {
				c.parkedChat = &stagedComposerDraft{
					composerDraft: composerDraft{c.draft, c.attachments}, cwd: s.newChatCWD,
					modelRef: s.newChatModelRef, sessionID: c.createdSessionID,
				}
			}
		} else {
			c.rememberDraft(priorID)
		}
		c.stagedChat = false
		c.createdSessionID = ""
		s.newChatCWD, s.newChatModelRef = "", ""
		c.restoreDraft(id)
		// 从本地新建草稿返回时，Runtime 的会话 ID 并没有变化。
		// 仍要恢复末尾跟随，和切到另一会话的行为一致。
		s.chatScroll.resumeAtEnd()
		s.renamingID = ""
	}
	if id == priorID {
		apply()
		a.NotifyChange()
		return
	}
	c.startAction(a.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		if err := a.SwitchChat(ctx.ctx, id); err != nil {
			return func() { s.showToast(locales.ErrorSwitch() + err.Error()) }
		}
		return apply
	})
}

// NewChat 新建对话；供菜单调用。
func (s *Screen) NewChat() { s.newChat() }

// ClearChat 清空当前对话；供菜单调用。
func (s *Screen) ClearChat() { s.clearChat() }

// compact 触发一次手动上下文压缩。
//
// 只做准入并快速返回；结果通过 session.compact_state 通知下发，
// 由 timeline 消费后在消息流里显示成果。
func (s *Screen) compact() {
	if !s.chatActionReady() || compactBlocking(s.app.Timeline().Compact()) {
		return
	}
	s.composer.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		id, err := s.app.Compact(ctx.ctx)
		if err != nil {
			return func() { s.showToast(locales.ErrorCompact() + err.Error()) }
		}
		return func() { s.app.Timeline().ExpectManualCompact(id) }
	})
}

// CheckUpdate 在启动后检查 App 自身更新。
//
// 静默进行：离线、已是最新或开发构建都不打扰用户。
func (s *Screen) CheckUpdate() {
	if !s.updater.Enabled() {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		s.updater.Check(ctx, s.app.NotifyChange)
	}()
}

// installUpdate 下载并安装更新。
func (s *Screen) installUpdate() {
	if s.app.Starting() || s.status.runtimeUpdateInProgress() {
		return
	}
	if s.composer.busy() || s.app.AppRestartBlocked() {
		s.showToast(locales.AppUpdateWaitForTask())
		return
	}
	if s.updater.State() == UpdateReady {
		s.updater.restart()
		return
	}
	job, ok := s.updater.beginInstall()
	if !ok {
		return
	}
	s.app.NotifyChange()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		s.updater.runInstall(ctx, job, s.app.NotifyChange, func() bool { return !s.app.AppRestartBlocked() })
	}()
}

// CanUninstall 不让卸载发起的关闭打断本 App 的任务、恢复或安装。
func (s *Screen) CanUninstall() bool {
	installing, _, _ := s.status.installState()
	update := s.updater.State()
	return !installing && !s.app.Starting() && !s.status.runtimeUpdateInProgress() &&
		!s.composer.busy() && !s.resumePending() && !s.app.AppRestartBlocked() &&
		update != UpdateDownloading && update != UpdateRestarting && update != UpdateReady
}

// AllowUpdateQuit 在 MyGo 真正退出前复查，避免下载期间接管的任务被重启打断。
func (s *Screen) AllowUpdateQuit() bool {
	if s.updater.State() != UpdateRestarting || (!s.composer.busy() && !s.app.AppRestartBlocked()) {
		return true
	}
	s.showToast(locales.AppUpdateWaitForTask())
	return false
}

// UpdateQuitCanceled 恢复已验签的更新入口，不必重新下载。
func (s *Screen) UpdateQuitCanceled() {
	if s.updater.State() == UpdateRestarting {
		s.updater.cancelRestart()
		s.app.NotifyChange()
	}
}

// autoTitle 在首条消息后为会话生成标题。
//
// 只在该会话还没有标题（或标题仍是 cwd 默认值）时执行，
// 避免覆盖用户手动改过的标题。
func (s *Screen) autoTitle(text string) {
	sessions := s.app.Sessions()
	if !s.app.SupportsSessionModelSwitch() || sessions == nil {
		return
	}
	snapshot := sessions.Current()
	if snapshot == nil || !shouldAutoTitle(*snapshot) {
		return
	}
	title := deriveSessionTitle(text)
	if title == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = sessions.Rename(ctx, snapshot.ID, title)
}

// deleteSession requests confirmation for a non-current chat.
func (s *Screen) deleteSession(id string) { s.requestChatConfirmation(false, id) }

// composerRunTarget reads only App state so the worker may recheck immediately
// before sending a run command. Runtime still makes the authoritative decision.
func (s *Screen) composerRunTarget() (*timeline.Run, *timeline.Controller) {
	a := s.app
	if a.Status() != app.StatusReady || a.CurrentSessionID() == "" {
		return nil, nil
	}
	tl, control := a.Timeline(), a.Control()
	run := tl.Run()
	if control == nil || !run.Active() || run.ID == "" || composerRunBlocked(run, tl.Interaction() != nil) {
		return nil, nil
	}
	return run, control
}

// 压缩阶段被 composerRunBlocked 挡住（不能发消息），但 Runtime 允许取消，
// 所以单独给停止按钮一条路径。
func (s *Screen) compactRunTarget() (*timeline.Run, *timeline.Controller) {
	a := s.app
	if a.Status() != app.StatusReady || a.CurrentSessionID() == "" {
		return nil, nil
	}
	tl, control := a.Timeline(), a.Control()
	run := tl.Run()
	if control == nil || !run.Active() || run.ID == "" || !run.CanControl {
		return nil, nil
	}
	if run.Phase != protocol.AgentRunPhaseCompact && run.Stage != timeline.StageCompact {
		return nil, nil
	}
	return run, control
}

// 等确认或回答时 composerRunBlocked 为真（不能发消息），
// 但用户可能不想回答、直接结束本轮，Runtime 也允许取消。
func (s *Screen) interactionRunTarget() (*timeline.Run, *timeline.Controller) {
	a := s.app
	if a.Status() != app.StatusReady || a.CurrentSessionID() == "" {
		return nil, nil
	}
	tl, control := a.Timeline(), a.Control()
	run := tl.Run()
	if control == nil || !run.Active() || run.ID == "" || !run.CanControl || tl.Interaction() == nil {
		return nil, nil
	}
	return run, control
}

func (s *Screen) composerRunAction() (*timeline.Run, *timeline.Controller) {
	c := s.composer
	if c.busy() || c.stagedChat {
		return nil, nil
	}
	run, control := s.composerRunTarget()
	if run == nil {
		// 等决策与压缩都不能发消息，但都可以取消。
		run, control = s.interactionRunTarget()
	}
	if run == nil {
		run, control = s.compactRunTarget()
	}
	if c.cancelPending(run) {
		return nil, nil
	}
	return run, control
}

// steer queues a text note. A blocked steer must never fall back to send.
func (s *Screen) steer(text string) {
	c := s.composer
	if text == "" || len(c.Attachments()) != 0 {
		return
	}
	run, control := s.composerRunAction()
	if run == nil {
		return
	}
	c.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		latest, current := s.composerRunTarget()
		if current != control || latest == nil || latest.ID != run.ID {
			return func() {}
		}
		if err := control.Steer(ctx.ctx, run.ID, newClientMsgID(), text); err != nil {
			return func() { s.showToast(locales.ErrorSteer() + err.Error()) }
		}
		return func() {
			c.Clear()
			// 补充说明也回到末尾，否则看不到刚发出的那条。
			s.chatScroll.resumeAtEnd()
		}
	})
}

// resumeRun 继续一个失败但可恢复的 run。
//
// 只在 run 声明 resume_available 时可用：Runtime 保留了下一次请求
// 需要的状态，重发消息会丢掉已完成的工具结果，继续才是正确动作。
func (s *Screen) resumeRun(runID string) {
	if s.composer.busy() || s.composer.stagedChat || s.updater.blocksNewWork() {
		return
	}
	run := s.app.Timeline().Run()
	if run == nil || run.ID != runID {
		return
	}
	sessionID, control := s.resumeTarget(run)
	if control == nil || control.ResumePending(run) {
		return
	}
	s.composer.startAction(s.app.NotifyChange, func() func() {
		if id, current := s.resumeTarget(run); id != sessionID || current != control {
			return func() {}
		}
		ctx := contextWithTimeout()
		defer ctx.cancel()
		if err := control.Resume(ctx.ctx, sessionID, run); err != nil {
			return func() {
				if id, current := s.resumeTarget(run); id == sessionID && current == control {
					// RPC 错误也可能包含上游原文，不能放进 toast。
					s.showToast(locales.ErrorResume())
				}
			}
		}
		return func() {}
	})
}

// removeSteering 撤回一条排队中的运行中消息。
func (s *Screen) removeSteering(id string) {
	run, control := s.composerRunAction()
	if run == nil || id == "" {
		return
	}
	s.composer.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		latest, current := s.composerRunTarget()
		if current != control || latest == nil || latest.ID != run.ID {
			return func() {}
		}
		if err := control.SteerRemove(ctx.ctx, run.ID, id); err != nil {
			return func() { s.showToast(locales.ErrorSteerRemove() + err.Error()) }
		}
		return func() {}
	})
}

// startRename 进入会话重命名编辑态。
func (s *Screen) startRename(info protocol.SessionInfo) {
	s.renamingID = info.ID
	s.renameDraft = sessionLabel(info)
	s.renameFocus = true
	s.app.NotifyChange()
}

// commitRename 提交会话重命名。
func (s *Screen) commitRename(id string) {
	title := s.renameDraft
	s.renamingID = ""
	s.renameDraft = ""
	if title == "" {
		return
	}
	sessions := s.app.Sessions()
	if sessions == nil {
		return
	}
	s.composer.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		if err := sessions.Rename(ctx.ctx, id, title); err != nil {
			return func() { s.showToast(locales.ErrorRename() + err.Error()) }
		}
		return func() {}
	})
}

// needsModelSetup 报告是否还没有配置任何模型。
//
// 配置尚未加载时返回 false：宁可先显示正常界面，
// 也不要因为加载中而闪一下引导页。
func (s *Screen) needsModelSetup() bool {
	config := s.app.Config()
	if config == nil {
		return false
	}
	return len(config.Models) == 0
}

// 这是硬前置：没有模型无法对话，所以直接给一个明确的动作，
// 而不是让用户先输入再收到错误。
func (s *Screen) modelSetup(c *ui.Context, theme Theme) {
	ui.Column(c).FillWidth().Shrink(0).AlignItems(ui.Center).Gap(14).Children(func() {
		ui.Text(c, locales.SetupTitle()).FontSize(18).Bold().
			TextColor(nrgba(theme.Text)).TextAlign(ui.Center)
		ui.Text(c, locales.SetupBody()).FontSize(metaFontSize).
			TextColor(nrgba(theme.TextMuted)).TextAlign(ui.Center)
		if actionCursor(ui.PrimaryButton(c, locales.SetupAction()), true).Clicked() {
			openModelWizard(s.app)
		}
	})
}
