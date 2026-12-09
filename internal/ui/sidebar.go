package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 侧栏行高：两行内容（标题 + 目录与时间）。
const (
	sessionRowHeight  float32 = 44
	sessionRowPadding float32 = 5
)

func (s *Screen) sidebarAnimation(c *ui.Context, layout ui.Element, available bool) float32 {
	if !available {
		s.sidebarOpen = false
		return layout.Jump("sidebar-width", 0)
	}
	var target float32
	if s.sidebarOpen {
		target = s.sidebarTargetWidth(c)
	}
	return layout.AnimateWith("sidebar-width", target, 160*time.Millisecond, ui.EaseOut)
}

func (s *Screen) sidebar(c *ui.Context, theme Theme, sessions *session.Store) {
	msg := locales.In(c.Locale())
	// 动画只改变外层宽度；内部保持原尺寸，避免文字和控件反复换行。
	ui.Box(c).Key("session-sidebar").Width(s.sidebarExtent).Shrink(0).FillHeight().Clip().
		Disabled(!s.sidebarOpen).DimDisabled(false).AccessHidden(!s.sidebarOpen).Children(func() {
		ui.Column(c).Width(s.sidebarTargetWidth(c)).Shrink(0).FillHeight().Padding(8).Gap(4).
			Background(nrgba(theme.Surface)).Role(ui.RoleNavigation).Label(msg.ActionSessions()).Children(func() {
			s.sidebarHeader(c, theme, msg)
			currentID := sessions.CurrentID()
			groups := s.sessionGroups(sessions)
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for _, group := range groups {
						if group.cwd != "" || s.sessionGroupMode == sessionGroupCWD {
							ui.Text(c, sessionGroupLabel(group.cwd)).FillWidth().Padding(6, 4, 2, 4).
								FontSize(11).Bold().SingleLine().Ellipsis("…").
								TextColor(nrgba(theme.TextFaint)).Tooltip(sessionGroupLabel(group.cwd))
						}
						for _, info := range group.sessions {
							s.sessionRow(c.Key(info.ID), theme, msg, info, info.ID == currentID)
						}
					}
				})
			})
		})
	})
}

// sidebarHeader 是侧栏标题行：标题、分组开关、新建。
//
// 分组开关放在这里而不是设置页：它是看列表时的临时视角，
// 不是需要长期保存的偏好。
func (s *Screen) sidebarHeader(c *ui.Context, theme Theme, msg locales.Messages) {
	ui.Row(c).FillWidth().Padding(2, 4).Gap(2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, msg.ActionSessions()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted)).Grow(1)
		grouped := s.sessionGroupMode == sessionGroupCWD
		label := msg.GroupByFolder()
		if grouped {
			label = msg.GroupByRecent()
		}
		if quietGlyphAction(c, theme, "≡", label, s.sidebarOpen).Clicked() {
			if grouped {
				s.sessionGroupMode = sessionGroupRecent
			} else {
				s.sessionGroupMode = sessionGroupCWD
			}
			s.app.NotifyChange()
		}
		if quietGlyphAction(c, theme, "+", msg.MenuNewChat(), s.sidebarOpen && !s.composer.busy()).Clicked() {
			s.newChat()
		}
	})
}

// sessionGroups 按当前模式排列会话。
//
// 不分组时直接用 Store.List 的顺序：它把当前会话固定在首位，
// 其余按最近活动排，正在看的那行不会因为 updated_at 变化而跳走。
//
// 分组时不能沿用那个顺序：当前会话被提到首位，它所在的组也跟着
// 排到最前，切一次会话整个列表就重排。这里按 updated_at 重排后分组，
// 组的位置只由目录决定，与当前选中哪个会话无关。
func (s *Screen) sessionGroups(sessions *session.Store) []sessionGroup {
	list := sessions.List()
	if s.sessionGroupMode == sessionGroupCWD {
		list = sortSessionsByActivity(list)
	}
	return groupSessions(list, s.sessionGroupMode)
}

func (s *Screen) sessionRow(c *ui.Context, theme Theme, msg locales.Messages, info protocol.SessionInfo, attached bool) {
	label := sessionLabel(info)
	// 本地草稿不改变 attachment；当前显示的对话由输入卡统一提示只读。
	selected := attached && !s.composer.stagedChat
	if info.ClientCount > 1 && !selected {
		label += " · " + msg.OtherClientLabel()
	}
	canAct := s.sidebarOpen && !s.composer.busy()
	row := ui.Row(c).FillWidth().MinHeight(sessionRowHeight).Radius(6).Gap(6).
		Padding(sessionRowPadding, 6).AlignItems(ui.Center)
	if selected {
		row.Background(nrgba(theme.Background))
	}
	row.Children(func() {
		// 当前会话在分组模式下不再置顶，用一条竖线标出位置，
		// 否则用户要在几个目录组里找自己正在看的那个。
		if selected {
			ui.Box(c).Width(2).FillHeight().Radius(1).Shrink(0).Background(nrgba(theme.Accent))
		}
		if selected && s.renamingID == info.ID {
			input := ui.TextInput(c, &s.renameDraft).Grow(1).MinWidth(0).FontSize(metaFontSize).Label(label).Disabled(!canAct)
			if s.renameFocus {
				input.AutoFocus()
				s.renameFocus = false
			}
			if input.Submitted() {
				s.commitRename(info.ID)
			}
			return
		}
		button := quietAction(c, theme, label, canAct).Grow(1).MinWidth(0).Justify(ui.Start).
			AccessSelected(selected).Tooltip(label)
		button.Children(func() {
			ui.Column(c).FillWidth().Gap(1).Children(func() {
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
					sessionStatusDot(c, theme, info.Status)
					ui.Text(c, label).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).
						FontSize(metaFontSize).TextColor(nrgba(theme.Text))
				})
				if meta := sessionMeta(msg, info, s.sessionGroupMode, label, c.Now()); meta != "" {
					ui.Text(c, meta).SingleLine().Ellipsis("…").FontSize(11).
						TextColor(nrgba(theme.TextFaint))
				}
			})
		})
		if canAct && selected && button.DoubleClicked() {
			s.startRename(info)
		} else if canAct && !selected && button.Clicked() {
			s.switchChat(info.ID)
		}
		if !attached && info.Status == protocol.SessionStatusIdle && info.ClientCount == 0 {
			if quietGlyphAction(c, theme, "×", msg.ActionDeleteChat(), canAct).Clicked() {
				s.deleteSession(info.ID)
			}
		}
	})
}

// sessionStatusDot 只给需要用户注意的状态画点。
//
// 空闲会话不画：每个空闲行都带一个灰点只会变成噪音。
func sessionStatusDot(c *ui.Context, theme Theme, status protocol.SessionStatus) {
	switch status {
	case protocol.SessionStatusRunning:
		ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(nrgba(theme.Accent))
	case protocol.SessionStatusWaiting, protocol.SessionStatusCompacting:
		ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Border(1.5, nrgba(theme.Accent))
	}
}
