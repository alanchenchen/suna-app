package ui

import (
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// composerDock 让输入、操作和上下文摘要共享一张卡，工作进度留在消息流。
func (s *Screen) composerDock(c *ui.Context, theme Theme, draft bool, padding float32) {
	var run *timeline.Run
	var steering []*timeline.Steering
	pending := false
	if !draft {
		tl := s.app.Timeline()
		run, steering, pending = tl.Run(), tl.Steering(), tl.Interaction() != nil || compactBlocking(tl.Compact()) || s.resumePending()
	}
	s.composer.View(c, theme, run, steering, pending, s.submit, s.steer, s.cancel, padding, func() {
		footer := ui.Column(c).FillWidth().Gap(2).Padding(1, 8, 7, 8)
		footer.Children(func() {
			s.chatActionControls(c, theme)
			if !draft && observingChat(run, s.app.Timeline().Interaction()) {
				ui.Text(c, locales.In(c.Locale()).ObservingRun()).Padding(2, 7, 4, 7).FontSize(hintFontSize).
					TextColor(nrgba(theme.TextMuted))
			}
		})
	})
}

// liveTail 复用消息流的滚动锚点；向上阅读时，进度随末尾滚出视野。
func (s *Screen) liveTail(theme Theme) func(*ui.Context) {
	tl := s.app.Timeline()
	run, state := tl.Run(), tl.Compact()
	if runStatusLabel(run) == "" && !compactBlocking(state) {
		return nil
	}
	return func(c *ui.Context) {
		ui.Column(c).FillWidth().Gap(4).Padding(3, 0).Children(func() {
			blocked := s.composer.inputBlocked(run, tl.Interaction() != nil) || s.updater.blocksNewWork()
			if runStatusFailed(run) {
				id, control := s.resumeTarget(run)
				var resume func()
				if control != nil && s.composer.onResume != nil {
					resume = func() {
						// 点击可能来自上一帧；同一连接、会话和失败版本才可继续。
						if currentID, current := s.resumeTarget(run); currentID == id && current == control {
							s.composer.onResume(run.ID)
						}
					}
				}
				failedRunStatus(c, theme, run, blocked, control != nil && control.ResumePending(run), resume)
			} else if !compactBlocking(state) || (run != nil && run.Active() && run.Stage != timeline.StageCompact && run.Phase != protocol.AgentRunPhaseCompact) {
				s.composer.statusLine(c, theme, run, blocked)
			}
			if label := compactWaitStatus(c, locales.In(c.Locale()), state, s.app.Timeline().CompactReceivedAt()); label != "" {
				ui.Text(c, label).Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
		})
	}
}
