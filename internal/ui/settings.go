package ui

import (
	"context"
	"reflect"
	"slices"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// segmentedControl 是分段式选择器：外框是一个胶囊，选项选中时换成浮起的高亮块。
// 返回容器元素；每个选项由调用方构建，必须能用 selected 样式的表面高亮。
func segmentedControl(c *ui.Context, theme Theme, children func()) ui.Element {
	return ui.Row(c).FillWidth().Height(settingsTabsHeight).Role(ui.RoleTabList).Gap(2).
		Padding(3).Radius(11).Background(nrgba(theme.Surface)).
		Border(1, nrgba(theme.Border)).Children(children)
}

// segmentedTab 是分段选择器里的一个选项：选中时浮起并带淡投影，颜色变化有过渡。
func segmentedTab(c *ui.Context, theme Theme, label string, enabled, selected bool) ui.Element {
	button := quietTextAction(c, theme, label, enabled).Role(ui.RoleTab).AccessSelected(selected)
	button.Grow(1).Justify(ui.Center).Radius(8)
	if selected {
		button.Background(nrgba(theme.SurfaceRaised)).DimDisabled(false).
			Shadow(0, 1, 5, 0, nrgba(theme.Shadow)).
			Transition(ui.ElementTransition{Duration: 180 * time.Millisecond, Colors: true, Shadows: true, Ease: ui.EaseOut})
	}
	return button
}

// inlineSegmented 是字段行里的紧凑分段选择器（外观、语言），不占整行高度，
// 和左侧字段名同一行，读起来是“设置项的值”而不是一级导航。
func inlineSegmented(c *ui.Context, theme Theme, children func()) ui.Element {
	return ui.Row(c).Gap(2).Padding(2).Radius(9).Background(nrgba(theme.Surface)).
		Border(1, nrgba(theme.Border)).Shrink(0).Children(children)
}

// SettingsTab 是设置窗口的页签。
type SettingsTab uint8

const (
	SettingsGeneral SettingsTab = iota
	SettingsModels
	SettingsAdvanced
	SettingsAbout
)

// Settings 是设置窗口的根视图；视图状态只在本窗口的 UI 线程读写。
type Settings struct {
	app   *app.App
	theme Theme
	tab   SettingsTab

	update       func(func())
	closed       bool
	cancel       context.CancelFunc
	busy         bool
	err          string
	dismissError bool
	saved        bool

	// 只记录已加载资源的连接，不把旧连接标记为已加载。
	resourcesFor       *protocol.HelloResult
	resourceErrors     [3]error           // Skill, MCP, memory；仅属于 resourcesFor
	loadingResources   bool               // 资源列表加载中；不占用 busy
	mcpPending         map[string]bool    // 正在切换的 MCP server；不占用 busy
	openAttachmentPath func(string) error // nil 时使用系统打开器
	workspace          workspaceEditor
	versions           settingsVersions
	memoryConfirm      memoryConfirmation
	guard              guardProposal
}

// memoryConfirmation 保存用户确认时看到的连接和记忆快照，避免对变化后的数据操作。
type memoryConfirmation struct {
	open  bool
	clear bool
	hello *protocol.HelloResult
	item  protocol.MemoryItem
	items []protocol.MemoryItem
}

func copyMemories(items []protocol.MemoryItem) []protocol.MemoryItem {
	copy := slices.Clone(items)
	for i := range copy {
		copy[i].Tags = slices.Clone(copy[i].Tags)
	}
	return copy
}

func NewSettings(a *app.App) *Settings {
	return &Settings{app: a, theme: LightTheme(), workspace: workspaceEditor{pick: pickWorkspaceDirectory}}
}

func (s *Settings) SetTheme(theme Theme) { s.theme = theme }

// BindWindow 将后台任务结果交给设置窗口自己的 Window.Update。
func (s *Settings) BindWindow(update func(func())) { s.update = update }

// Close 取消等待中的 RPC，不撤销 Runtime 已经提交的配置。
func (s *Settings) Close() {
	s.closed = true
	s.versions.cancelCheck()
	s.workspace.confirm = false
	s.memoryConfirm = memoryConfirmation{}
	s.guard = guardProposal{}
	if s.cancel != nil {
		s.cancel()
	}
}

// settingsListMaxHeight 是设置页里单个资源列表（Skill / MCP / 记忆）的高度上限。
//
// 不限高时，几十个 Skill 会把 MCP 和记忆推到屏幕外，用户只能在外层页面里
// 滚很久。限高后每块都在自己的区域内滚，三块都能一眼看到。
const settingsListMaxHeight float32 = 240

func (s *Settings) View(c *ui.Context) {
	c.SetTheme(mygoTheme(s.theme))
	theme, config := s.theme, s.app.Config()
	s.invalidateWorkspaceProposal(config)
	s.invalidateMemoryConfirmation()
	s.invalidateGuardProposal(config)
	ui.Column(c).Fill().Background(nrgba(theme.Background)).Padding(16).Gap(16).Children(func() {
		s.tabs(c)
		ui.Scroll(c).Grow(1).FillWidth().Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				switch s.tab {
				case SettingsModels:
					s.models(c, theme, config)
				case SettingsAdvanced:
					s.advanced(c, theme, config)
				case SettingsAbout:
					s.about(c, theme)
				default:
					s.general(c, theme, config)
				}
				if s.busy {
					ui.Text(c, locales.SettingsLoading()).FillWidth().TextColor(nrgba(theme.TextMuted))
				}
			})
		})
	})
	s.confirmWorkspace(c, theme)
	s.confirmMemory(c, theme)
	s.confirmGuard(c, theme)
	if s.dismissError {
		c.CloseToast("settings-action-error")
		s.dismissError = false
	}
	if s.saved {
		c.AddToast(settingsToast("settings-action-success", locales.In(c.Locale()).SettingsUpdated(), "success"))
		s.saved = false
	}
	s.versions.showFeedback(c)
	if s.err != "" {
		c.AddToast(settingsToast("settings-action-error", s.err, "error"))
		s.err = ""
	}
	topToasts(c, theme, settingsToastTop)
}

// run 使设置操作串行；后台只处理请求，所有字段变更回到窗口线程。
func (s *Settings) run(work func(context.Context) func()) {
	if s.busy || s.closed || s.update == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	s.busy, s.err, s.cancel = true, "", cancel
	s.dismissError = true
	update := s.update
	go func() {
		defer cancel()
		apply := work(ctx)
		update(func() {
			if s.closed {
				return
			}
			s.busy, s.cancel = false, nil
			apply()
		})
	}()
}

func (s *Settings) request(work func(context.Context) error) {
	s.run(func(ctx context.Context) func() {
		err := work(ctx)
		return func() {
			if err != nil {
				s.err = err.Error()
			} else {
				s.saved = true
			}
		}
	})
}

// runBackground 在后台执行一个请求，不占用 busy。
//
// 用于耗时不可控但不应阻塞窗口的操作：MCP 启动要拉起子进程并握手，
// 可能几十秒。与 run 的区别是只禁止同一目标重复提交，其他控件保持可用。
func (s *Settings) runBackground(work func(context.Context) func()) {
	if s.closed || s.update == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), requestTimeout)
	update := s.update
	go func() {
		defer cancel()
		apply := work(ctx)
		update(func() {
			if s.closed {
				return
			}
			apply()
		})
	}()
}

func (s *Settings) tabs(c *ui.Context) {
	msg := locales.In(c.Locale())
	segmentedControl(c, s.theme, func() {
		s.tabButton(c, s.theme, SettingsGeneral, msg.SettingsGeneral())
		s.tabButton(c, s.theme, SettingsModels, msg.SettingsModels())
		s.tabButton(c, s.theme, SettingsAdvanced, msg.SettingsAdvanced())
		s.tabButton(c, s.theme, SettingsAbout, msg.SettingsAbout())
	})
}

func (s *Settings) tabButton(c *ui.Context, theme Theme, tab SettingsTab, label string) {
	selected := s.tab == tab
	button := segmentedTab(c, theme, label, !selected && !s.busy && !s.workspace.picking, selected)
	if button.Clicked() {
		s.tab, s.err = tab, ""
	}
}

// 外观只影响 App 自身，不读写 Runtime 的 theme（那是 TUI 的主题名）。
// 会话工作目录不在这里：共享工作区只是 Guard 的边界。
func (s *Settings) general(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	ui.Column(c).FillWidth().Gap(18).Children(func() {
		s.appearanceField(c, theme)
		s.languageField(c, theme)
		s.workspaceField(c, theme, config)
		s.attachmentsField(c, theme)
	})
}

// 切换立即生效：视图是状态的纯函数，下一帧就重建为新语言。
func (s *Settings) languageField(c *ui.Context, theme Theme) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Text(c, locales.SettingsLanguage()).FontSize(bodyFontSize).
			TextColor(nrgba(theme.Text)).Grow(1)
		current := c.Locale()
		options := languageOptions()
		// 语言选项也用分段选择器，与页签、外观保持同一种选中样式。
		inlineSegmented(c, theme, func() {
			for _, option := range options {
				lang := option
				selected := current == lang.Tag
				button := quietTextAction(c, theme, lang.Label, !s.busy && !selected).
					Role(ui.RoleTab).AccessSelected(selected).Padding(3, 10).Radius(7)
				if selected {
					button.Background(nrgba(theme.SurfaceRaised)).DimDisabled(false).
						Shadow(0, 1, 4, 0, nrgba(theme.Shadow))
				}
				if button.Clicked() {
					applyLanguage(lang.Tag)
					s.app.NotifyChange()
				}
			}
		})
	})
}

// 版本与更新属于 App 自身，不混在通用设置里。
func (s *Settings) about(c *ui.Context, theme Theme) {
	s.versionsSection(c, theme)
}

// attachmentsField 只展示当前聊天的图片位置，不创建目录。
func (s *Settings) attachmentsField(c *ui.Context, theme Theme) {
	sessionID := s.app.CurrentSessionID()
	dir, err := attachmentsDir(sessionID)
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(2).Children(func() {
			ui.Text(c, locales.SettingsAttachments()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
			label := locales.SettingsAttachmentsNoChat()
			if sessionID != "" {
				label = locales.SettingsAttachmentsThisChat()
				if err != nil {
					label += " · " + err.Error()
				}
			}
			ui.Text(c, label).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		})
		canOpen := sessionID != "" && err == nil && !s.busy
		if quietTextAction(c, theme, locales.ActionOpenFolder(), canOpen).Clicked() && canOpen {
			s.err = ""
			open := s.openAttachmentPath
			if open == nil {
				open = openPath
			}
			if err := openAttachments(dir, open); err != nil {
				s.err = err.Error()
			}
		}
	})
}

func (s *Settings) advanced(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	if status := s.configUnavailable(); status != "" {
		ui.Text(c, status).FillWidth().TextColor(nrgba(theme.TextMuted))
		return
	}
	s.guardField(c, theme, config)
	s.ensureResources()
	// 不把尚未加载或属于旧连接的缓存当成当前连接的空列表。
	hello := s.app.Hello()
	if hello == nil || s.resourcesFor != hello {
		if !s.busy {
			ui.Text(c, locales.SettingsLoading()).FillWidth().TextColor(nrgba(theme.TextMuted))
		}
		return
	}
	ui.Column(c).FillWidth().Gap(16).Children(func() {
		ui.Text(c, locales.SettingsAdvancedHint()).
			FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		if hello.Catalog.HasMethod(protocol.MethodSkillList) {
			if !s.resourceError(c, theme, 0, locales.SettingsSkillSection()) {
				s.skillsSection(c, theme)
			}
		}
		if !s.resourceError(c, theme, 1, locales.SettingsMCP()) {
			s.mcpSection(c, theme)
		}
		if hello.Catalog.HasMethod(protocol.MethodMemoryList) {
			if !s.resourceError(c, theme, 2, locales.SettingsMemorySection()) {
				s.memorySection(c, theme)
			}
		}
		if s.resourceErrors[0] != nil || s.resourceErrors[1] != nil || s.resourceErrors[2] != nil {
			if quietTextAction(c, theme, locales.ActionRetry(), !s.busy && s.update != nil).Clicked() {
				s.loadResources(hello)
			}
		}
	})
}

// ensureResources 首次渲染高级页时异步加载 Skill / MCP / 记忆。
func (s *Settings) ensureResources() {
	hello := s.app.Hello()
	if hello == nil || s.resourcesFor == hello || s.configUnavailable() != "" {
		return
	}
	s.loadResources(hello)
}

func (s *Settings) loadResources(hello *protocol.HelloResult) {
	if s.loadingResources {
		return
	}
	s.loadingResources = true
	s.runBackground(func(ctx context.Context) func() {
		// 三个列表互不依赖，分别记录结果；失败时不展示过期缓存。
		var errs [3]error
		if hello.Catalog.HasMethod(protocol.MethodSkillList) {
			errs[0] = s.app.LoadSkills(ctx)
		}
		if hello.Catalog.HasMethod(protocol.MethodMCPList) {
			errs[1] = s.app.LoadMCP(ctx)
		}
		if hello.Catalog.HasMethod(protocol.MethodMemoryList) {
			errs[2] = s.app.LoadMemory(ctx)
		}
		return func() {
			s.loadingResources = false
			if s.app.Hello() != hello || s.configUnavailable() != "" {
				return
			}
			s.resourcesFor, s.resourceErrors = hello, errs
		}
	})
}

func (s *Settings) resourceError(c *ui.Context, theme Theme, index int, label string) bool {
	err := s.resourceErrors[index]
	if err == nil {
		return false
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, label).Role(ui.RoleHeading).FontSize(metaFontSize).Bold().TextColor(nrgba(theme.Text))
		ui.Text(c, err.Error()).Role(ui.RoleAlert).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.Danger))
	})
	return true
}

// 列表限高内滚：Skill 可以多到几十个，不限高会把 MCP 和记忆推出屏幕，
// 用户只能在外层页面里滚很久。滚动条常显，否则看不出这里还能滚。
func (s *Settings) skillsSection(c *ui.Context, theme Theme) {
	skills := s.app.Skills()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, locales.SettingsSkillSection()).FontSize(metaFontSize).Bold().TextColor(nrgba(theme.Text))
		if len(skills) == 0 {
			ui.Text(c, locales.SettingsNoSkills()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			return
		}
		ui.Scroll(c).FillWidth().MaxHeight(settingsListMaxHeight).Scrollbars(true).
			Focusable().Label(locales.SettingsSkillSection()).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, skill := range skills {
					item := skill
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, item.Name).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
							if item.Description != "" {
								ui.Text(c, item.Description).FontSize(11).TextColor(nrgba(theme.TextFaint))
							}
						})
						if !item.CanToggle {
							ui.Text(c, locales.SettingsCannotToggle()).FontSize(11).TextColor(nrgba(theme.TextFaint))
							return
						}
						label := locales.ActionEnable()
						if item.Enabled {
							label = locales.ActionDisable()
						}
						if quietTextAction(c, theme, label, !s.busy).Clicked() {
							s.toggleSkill(item)
						}
					})
				}
			})
		})
	})
}

// mcpSection 使用每个 server 的公开操作，状态以 Runtime 推送为准。
func (s *Settings) mcpSection(c *ui.Context, theme Theme) {
	hello := s.app.Hello()
	canList := hello != nil && hello.Catalog.HasMethod(protocol.MethodMCPList)
	canToggle := canList && hello.Catalog.HasMethod(protocol.MethodMCPToggle)
	canReload := canList && hello.Catalog.HasMethod(protocol.MethodMCPReload)
	servers := s.app.MCPServers()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, locales.SettingsMCP()).FontSize(metaFontSize).Bold().TextColor(nrgba(theme.Text))
		if !canList {
			ui.Text(c, locales.SettingsMCPUnsupported()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			return
		}
		if !hello.Catalog.HasMethod(protocol.MethodMCPToggle) || !hello.Catalog.HasMethod(protocol.MethodMCPReload) {
			ui.Text(c, locales.SettingsMCPActionsUnsupported()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
		}
		if len(servers) == 0 {
			ui.Text(c, locales.SettingsNoMCP()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			return
		}
		// 与 Skill 同理：server 多时不能把记忆推出屏幕。
		ui.Scroll(c).FillWidth().MaxHeight(settingsListMaxHeight).Scrollbars(true).
			Focusable().Label(locales.SettingsMCP()).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, server := range servers {
					item := server
					pending := s.mcpPending[item.Name]
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							ui.Text(c, item.Name).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
							state := mcpStateLabel(item.State)
							if pending {
								// 切换请求在后台跑，先把状态说清楚，不让用户以为没反应。
								state = locales.McpStarting()
							}
							ui.Text(c, state).FontSize(11).TextColor(nrgba(theme.TextFaint))
							if item.Error != "" {
								ui.Text(c, item.Error).FontSize(11).TextColor(nrgba(theme.Danger))
							}
						})
						label := locales.ActionDisable()
						if item.State == protocol.MCPServerDisabled {
							label = locales.ActionEnable()
						}
						enabled := item.Name != "" && (item.State == protocol.MCPServerDisabled || item.State == protocol.MCPServerActive || item.State == protocol.MCPServerError)
						if quietTextAction(c, theme, label, enabled && canToggle && !pending).Clicked() && enabled && canToggle && !pending {
							s.toggleMCP(item)
						}
						reloadEnabled := item.Name != "" && item.State == protocol.MCPServerActive && canReload && !pending
						if quietTextAction(c, theme, locales.McpReload(), reloadEnabled).Clicked() && reloadEnabled {
							s.reloadMCP(item.Name)
						}
					})
				}
			})
		})
	})
}

func (s *Settings) memorySection(c *ui.Context, theme Theme) {
	memories := s.app.Memory()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.SettingsMemorySection()).FontSize(metaFontSize).Bold().
				TextColor(nrgba(theme.Text)).Grow(1)
			// 清空全部记忆：只列表非空时给入口，避免误触。
			if len(memories) > 0 {
				if quietTextAction(c, theme, locales.MemoryClear(), !s.busy).Clicked() {
					s.proposeMemoryClear(memories)
				}
			}
		})
		if len(memories) == 0 {
			ui.Text(c, locales.SettingsNoMemory()).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			return
		}
		ui.Scroll(c).FillWidth().MaxHeight(settingsListMaxHeight).Scrollbars(true).
			Focusable().Label(locales.SettingsMemorySection()).Children(func() {
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				for _, memory := range memories {
					item := memory
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
						ui.Text(c, item.Content).FontSize(metaFontSize).
							TextColor(nrgba(theme.TextMuted)).Grow(1)
						if quietTextAction(c, theme, locales.ActionDelete(), !s.busy).Clicked() {
							s.proposeMemoryDelete(item)
						}
					})
				}
			})
		})
	})
}

// 提议和确认均只在窗口线程执行；后台错误通过 request 返回窗口线程。
func (s *Settings) proposeMemoryDelete(item protocol.MemoryItem) {
	if s.closed || s.busy || s.update == nil || s.configUnavailable() != "" || s.app.Hello() == nil {
		return
	}
	item.Tags = slices.Clone(item.Tags)
	s.err = ""
	s.memoryConfirm = memoryConfirmation{open: true, hello: s.app.Hello(), item: item}
}

func (s *Settings) proposeMemoryClear(items []protocol.MemoryItem) {
	if s.closed || s.busy || s.update == nil || s.configUnavailable() != "" || s.app.Hello() == nil || len(items) == 0 {
		return
	}
	s.err = ""
	s.memoryConfirm = memoryConfirmation{open: true, clear: true, hello: s.app.Hello(), items: copyMemories(items)}
}

func (s *Settings) memoryConfirmationValid() bool {
	p := &s.memoryConfirm
	if !p.open || s.closed || s.busy || s.update == nil || s.configUnavailable() != "" || p.hello != s.app.Hello() {
		return false
	}
	items := s.app.Memory()
	if p.clear {
		return reflect.DeepEqual(p.items, items)
	}
	for _, item := range items {
		if item.ID == p.item.ID && reflect.DeepEqual(item, p.item) {
			return true
		}
	}
	return false
}

func (s *Settings) invalidateMemoryConfirmation() {
	if s.memoryConfirm.open && !s.memoryConfirmationValid() {
		s.memoryConfirm = memoryConfirmation{}
		s.err = locales.MemoryConfirmationStale()
	}
}

func (s *Settings) confirmMemory(c *ui.Context, theme Theme) {
	p := &s.memoryConfirm
	if !p.open {
		return
	}
	modalDialog(c, &p.open, func() {
		message := locales.MemoryDeleteConfirm()
		if p.clear {
			message = locales.MemoryClearConfirm()
		}
		ui.Text(c, message).Width(340).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		if !p.clear {
			ui.Text(c, p.item.Content).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			actionCursor(ui.Button(c, locales.ActionCancel()).AutoFocus(), true).OnClick(func() { s.memoryConfirm = memoryConfirmation{} })
			label := locales.MemoryConfirmDelete()
			if p.clear {
				label = locales.MemoryConfirmClear()
			}
			actionCursor(ui.PrimaryButton(c, label), true).OnClick(func() {
				if !s.memoryConfirmationValid() {
					s.invalidateMemoryConfirmation()
					return
				}
				proposal := s.memoryConfirm
				s.memoryConfirm = memoryConfirmation{}
				if proposal.clear {
					s.clearMemory()
				} else {
					s.deleteMemory(proposal.item)
				}
			})
		})
	}).Label(locales.SettingsMemorySection())
}

// mcpStateLabel 把 MCP 状态翻译成中文。
func mcpStateLabel(state protocol.MCPServerState) string {
	switch state {
	case protocol.MCPServerActive:
		return locales.McpActive()
	case protocol.MCPServerStarting:
		return locales.McpStarting()
	case protocol.MCPServerError:
		return locales.McpError()
	case protocol.MCPServerDisabled:
		return locales.McpDisabled()
	}
	return string(state)
}

func (s *Settings) toggleSkill(skill protocol.SkillInfo) {
	s.request(func(ctx context.Context) error {
		return s.app.SetSkillEnabled(ctx, skill.Name, skill.Scope, !skill.Enabled)
	})
}

// 不占用 busy：启动要拉起子进程并握手，可能几十秒，不能把整个窗口锁住。
// 只标记该 server 为 pending，避免重复点击。
func (s *Settings) toggleMCP(server protocol.MCPServerInfo) {
	if s.mcpPending[server.Name] {
		return
	}
	active := server.State == protocol.MCPServerDisabled
	if s.mcpPending == nil {
		s.mcpPending = map[string]bool{}
	}
	s.mcpPending[server.Name] = true
	s.runBackground(func(ctx context.Context) func() {
		err := s.app.ToggleMCP(ctx, server.Name, active)
		return func() {
			delete(s.mcpPending, server.Name)
			if err != nil {
				s.err = err.Error()
			}
		}
	})
}

// deleteMemory 删除一条记忆。
func (s *Settings) deleteMemory(memory protocol.MemoryItem) {
	s.request(func(ctx context.Context) error { return s.app.DeleteMemory(ctx, memory.ID) })
}

// reloadMCP 重载指定 server。同样不占用 busy。
func (s *Settings) reloadMCP(name string) {
	if s.mcpPending[name] {
		return
	}
	if s.mcpPending == nil {
		s.mcpPending = map[string]bool{}
	}
	s.mcpPending[name] = true
	s.runBackground(func(ctx context.Context) func() {
		err := s.app.ReloadMCP(ctx, name)
		return func() {
			delete(s.mcpPending, name)
			if err != nil {
				s.err = err.Error()
			}
		}
	})
}

// clearMemory 清空全部记忆。
func (s *Settings) clearMemory() {
	s.request(s.app.ClearMemory)
}
