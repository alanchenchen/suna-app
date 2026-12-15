package ui

import (
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// chatScroll 只保存当前会话的视口状态；消息高度和跟随由 List 实测。
type chatScroll struct {
	sessionID string
	list      ui.ListState
	position  ui.ScrollState
	// pendingFollow 在切换会话后置位，直到列表真的报告到底才清。
	// 首帧还没量出行高，AtEnd 不可信；只请求一次容易被丢掉。
	pendingFollow bool
}

// 同一会话从新建草稿返回时节点可能复用，明确请求末尾而不是只置 FollowEnd。
func (s *chatScroll) resumeAtEnd() {
	s.pendingFollow = true
	s.list.ScrollToEnd()
}

func (s *chatScroll) view(c *ui.Context, theme Theme, padding float32, sessionID string, v *TimelineView, source *timeline.Timeline, tail func(*ui.Context)) {
	if !s.list.FollowEnd || s.sessionID != sessionID {
		*s = chatScroll{sessionID: sessionID, list: ui.ListState{FollowEnd: true}}
		v.resetHistory()
		s.resumeAtEnd()
	} else if s.pendingFollow {
		// 列表已经量过行高还能到底，就不必再请求；否则再要一帧。
		if s.list.AtEnd() {
			s.pendingFollow = false
		} else {
			s.list.ScrollToEnd()
		}
	}

	ui.Column(c).Grow(1).FillWidth().Children(func() {
		v.viewHistory(c, theme, padding, sessionID, &s.list, &s.position, source, tail)
		// 跳转按钮浮在视口上；其显隐不会改变视口高度和当前阅读位置。
		s.jumpButtons(c, theme, padding)
	})
}

func (s *chatScroll) jumpButtons(c *ui.Context, theme Theme, padding float32) {
	atEnd := s.list.AtEnd()
	atTop := s.position.Y <= 0.5
	if atTop && atEnd {
		return
	}
	ui.Row(c).Key("timeline-jumps").Absolute().Right(padding).Bottom(6).Gap(6).Children(func() {
		if !atTop && jumpChip(c, theme, "↑", locales.JumpToTop()).Clicked() {
			s.list.ScrollTo(0, ui.Start)
			// 同一条长消息内跳转时，可见行没变，也要刷新按钮。
			c.Invalidate()
		}
		if !atEnd && jumpChip(c, theme, "↓", locales.JumpToBottom()).Clicked() {
			s.list.ScrollToEnd()
		}
	})
}

func jumpChip(c *ui.Context, theme Theme, icon, label string) ui.Element {
	chip := ui.ButtonBase(c).Key(label).Label(label).Cursor(ui.CursorPointer).Gap(4).Padding(5, 10).Radius(14).
		Background(nrgba(theme.SurfaceRaised)).
		Border(1, nrgba(theme.Border)).
		Shadow(0, 2, 8, 0, nrgba(theme.Shadow))
	chip.Children(func() {
		ui.Text(c, icon).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		ui.Text(c, label).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
	})
	return chip
}
