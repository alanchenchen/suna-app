package ui

import (
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// composerDock 让输入、操作和上下文摘要共享一张卡，工作进度留在消息流。
func (s *Screen) composerDock(c *ui.Context, theme Theme, draft bool, padding float32) {
	var run *timeline.Run
	var steering []*timeline.Steering
	var decision *decisionView
	if !draft {
		tl := s.app.Timeline()
		run, steering = tl.Run(), tl.Steering()
		// 决策与输入共用一张卡：Guard 不给输入框，AskUser 允许自定义时
		// 主输入框就是回答框。
		decision = s.card.build(c, theme, tl.Interaction(), s.reply)
	}
	// 刚提交过回答、卡片已经随着 resolved 消失：这时没有 decision 可读
	// answered，靠待清标记把旧答案收掉，否则会被当成下一条消息。
	if decision == nil && s.composer.pendingClear {
		s.composer.pendingClear = false
		s.composer.Clear()
	}
	s.composer.ViewWithDrag(c, theme, run, steering, decision, s.windowDragOver, s.submit, s.steer, s.cancel, padding, func() {
		footer := ui.Column(c).FillWidth().Gap(2).Padding(1, 8, 7, 8)
		// 决策进行中时底部操作与当前任务无关，但直接隐藏会让卡片高度跳动。
		// 保留位置并置灰：高度稳定，也说明此刻不能改模型或压缩。
		if decision != nil {
			footer.Disabled(true).DimDisabled(false).Opacity(0.45)
		}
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
	// 等用户决策时卡片自己说明状态，这里不再画一行空进度。
	waiting := run != nil && (run.Stage == timeline.StageAsk || run.Stage == timeline.StageGuard ||
		run.Phase == protocol.AgentRunPhaseAsk || run.Phase == protocol.AgentRunPhaseGuard)
	if waiting {
		return nil
	}
	// 记下实时看到的活动 run：只有亲眼看着跑完的才播放完成收尾。
	if run != nil && run.Active() {
		s.activeRun = run.ID
	}
	done := run != nil && run.State == protocol.AgentRunDone
	if done && !compactBlocking(state) {
		if s.doneRun != run.ID {
			s.doneRun = run.ID
			if s.activeRun == run.ID {
				s.doneAt = time.Now()
			}
		}
		if !s.doneLingerActive() {
			return nil
		}
	}
	// 失败与取消也要显示结束状态，所以不能只看 run.Active()。
	if run == nil && !compactBlocking(state) {
		return nil
	}
	return func(c *ui.Context) {
		if done && !compactBlocking(state) {
			// 收尾状态只在停留期内展示；过后收起，不把完成永久挂在底部。
			remaining := s.doneLingerRemaining(c.Now())
			if remaining <= 0 {
				s.doneAt = time.Time{}
				c.After(time.Millisecond)
				return
			}
			c.After(remaining)
			statusRow(c, theme, uiStageDone, locales.In(c.Locale()).PhaseDone(), s.doneAt)
			return
		}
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
			} else if compactBlocking(state) {
				// 阻塞式压缩（手动 / 硬上限）也走同一套状态行：茶杯 + 阶段标签 + 趣味文案。
				msg := locales.In(c.Locale())
				receivedAt := tl.CompactReceivedAt()
				label, ticking := compactWaitLabel(msg, state, receivedAt, c.Now())
				if ticking {
					c.After(time.Second)
				}
				if label != "" {
					compactStart := receivedAt
					if compactStart.IsZero() {
						compactStart = c.Now()
					}
					statusRow(c, theme, timeline.StageCompact, label, compactStart)
				}
			} else {
				s.composer.statusLine(c, theme, run, blocked)
				if label := compactWaitStatus(c, locales.In(c.Locale()), state, s.app.Timeline().CompactReceivedAt()); label != "" {
					ui.Text(c, label).Role(ui.RoleStatus).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
				}
			}
		})
	}
}

// doneLingerActive 报告本轮完成后的收尾状态是否仍在展示期。
func (s *Screen) doneLingerActive() bool {
	return s.doneRun != "" && !s.doneAt.IsZero()
}

func (s *Screen) doneLingerRemaining(now time.Time) time.Duration {
	if !s.doneLingerActive() {
		return 0
	}
	remaining := statusDoneLinger - now.Sub(s.doneAt)
	if remaining < 0 {
		remaining = 0
	}
	return remaining
}
