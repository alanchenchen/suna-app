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
	// contentWidth 是上一帧的内容宽度（窗口宽减侧栏）。
	// 宽度变化时列表会清空行高重排，偏移被夹紧后会被误判成用户上滚。
	contentWidth float32
}

// 同一会话从新建草稿返回时节点可能复用，明确请求末尾而不是只置 FollowEnd。
func (s *chatScroll) resumeAtEnd() {
	s.pendingFollow = true
	s.list.ScrollToEnd()
}

func (s *chatScroll) view(c *ui.Context, theme Theme, padding, width float32, sessionID string, v *TimelineView, source *timeline.Timeline, tail func(*ui.Context)) {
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
	} else if s.contentWidth != 0 && s.contentWidth != width && s.list.AtEnd() {
		// 窗口或侧栏宽度变化：列表清空行高重排，偏移被夹紧后会被误判成用户上滚。
		// 上一帧还在底部就继续贴底，别让内容停在半路。
		s.resumeAtEnd()
	}
	s.contentWidth = width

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
