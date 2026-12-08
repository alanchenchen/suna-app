package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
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
			ui.Row(c).FillWidth().Padding(2, 4).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, msg.ActionSessions()).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted)).Grow(1)
				if quietGlyphAction(c, theme, "+", msg.MenuNewChat(), s.sidebarOpen && !s.composer.busy()).Clicked() {
					s.newChat()
				}
			})
			currentID := sessions.CurrentID()
			ui.Scroll(c).Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					// 当前会话固定在首位，其余按最近活动排序。
					// 用一条分隔线表明这个固定位置，否则用户会以为它只是碰巧在最上面。
					for _, info := range sessions.List() {
						s.sessionRow(c.Key(info.ID), theme, info, info.ID == currentID)
						if info.ID == currentID && sessions.Count() > 1 {
							ui.Box(c).Key("session-pinned-divider").FillWidth().Height(1).Shrink(0).
								Margin(4, 0).Background(nrgba(theme.Border)).Role(ui.RoleNone)
						}
					}
				})
			})
		})
	})
}

func (s *Screen) sessionRow(c *ui.Context, theme Theme, info protocol.SessionInfo, attached bool) {
	msg := locales.In(c.Locale())
	label := sessionLabel(info)
	// 本地草稿不改变 attachment；当前显示的对话由输入卡统一提示只读。
	selected := attached && !s.composer.stagedChat
	if info.ClientCount > 1 && !selected {
		label += " · " + msg.OtherClientLabel()
	}
	canAct := s.sidebarOpen && !s.composer.busy()
	row := ui.Row(c).FillWidth().MinHeight(32).Radius(6).Gap(4).AlignItems(ui.Center)
	if selected {
		row.Background(nrgba(theme.Background))
	}
	row.Children(func() {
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
		button := quietAction(c, theme, label, canAct).Grow(1).MinWidth(0).Gap(6).Justify(ui.Start).
			AccessSelected(selected).Tooltip(label)
		button.Children(func() {
			// 状态点：运行中是实心，等待审批/压缩中是空心。
			// 后两种状态需要用户处理或正在占用会话，不能看起来像空闲。
			switch info.Status {
			case protocol.SessionStatusRunning:
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(nrgba(theme.Accent))
			case protocol.SessionStatusWaiting, protocol.SessionStatusCompacting:
				ui.Box(c).Size(6, 6).Radius(3).Shrink(0).Border(1.5, nrgba(theme.Accent))
			}
			ui.Text(c, label).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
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
