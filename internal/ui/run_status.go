package ui

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

var (
	runRetryIcon   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M16 8a6.3 6.3 0 1 0 .4 3.4M16 4.5V8h-3.5"/></svg>`))
	runFailureIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round"><circle cx="10" cy="10" r="6.5"/><path d="M10 6.7v3.8m0 2.7v.1"/></svg>`))
)

func retryCountdown(msg locales.Messages, run *timeline.Run, now time.Time) (string, time.Duration) {
	remaining := retryRemaining(run, now)
	if remaining <= 0 {
		return "", 0
	}
	// 向上取整，不显示虚假的 0s；下一次只在显示值变化时刷新。
	seconds := (remaining-1)/time.Second + 1
	return msg.RunRetryCountdown(strconv.FormatInt(int64(seconds), 10)), remaining - (seconds-1)*time.Second
}

func retryRunStatus(c *ui.Context, theme Theme, run *timeline.Run) {
	msg := locales.In(c.Locale())
	title := retryHeading(msg, run)
	countdown, tick := retryCountdown(msg, run, c.Now())
	if tick > 0 {
		c.After(tick)
	}
	// 倒计时不放进朗读状态节点，避免每秒重复播报。
	runNotice(c, theme, runRetryIcon, false, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Wrap().Children(func() {
			ui.Text(c, title).Role(ui.RoleStatus).MinWidth(0).FontSize(metaFontSize).TextColor(nrgba(theme.Text))
			if countdown != "" {
				ui.Text(c, countdown).SingleLine().Shrink(0).FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
			}
		})
		if detail := modelDiagnostic(msg, run.Error); detail != "" {
			runNoticeDetail(c, theme, detail)
		}
	})
}

func retryHeading(msg locales.Messages, run *timeline.Run) string {
	if run.Attempt > 0 {
		return msg.RunRetrying(strconv.Itoa(run.Attempt))
	}
	return msg.RunRetryingShort()
}

func retryRemaining(run *timeline.Run, now time.Time) time.Duration {
	if run.State != protocol.AgentRunRetrying || run.RetryReceivedAt.IsZero() || now.Before(run.RetryReceivedAt) ||
		run.DelayMs <= 0 || run.DelayMs > math.MaxInt64/int64(time.Millisecond) {
		return 0
	}
	return time.Duration(run.DelayMs)*time.Millisecond - now.Sub(run.RetryReceivedAt)
}

type modelIssue uint8

const (
	issueUnknown modelIssue = iota
	issueNetwork
	issueTimeout
	issueRateLimit
	issueAuth
	issueContext
	issueCancelled
	issueServer
)

func classifyModelIssue(err *protocol.ModelError) modelIssue {
	if err == nil {
		return issueUnknown
	}
	switch err.Kind {
	case protocol.ModelErrorNetwork:
		return issueNetwork
	case protocol.ModelErrorTimeout:
		return issueTimeout
	case protocol.ModelErrorRateLimit:
		return issueRateLimit
	case protocol.ModelErrorAuth:
		return issueAuth
	case protocol.ModelErrorContext:
		return issueContext
	case protocol.ModelErrorCancelled:
		return issueCancelled
	}
	switch err.StatusCode {
	case 408, 504, 524:
		return issueTimeout
	case 401, 403:
		return issueAuth
	case 429:
		return issueRateLimit
	}
	if err.StatusCode >= 500 && err.StatusCode <= 599 {
		return issueServer
	}
	return issueUnknown
}

// 只展示固定文案和合法的 HTTP 状态码；provider 错误正文、code、type 和模型引用可能含敏感信息。
func modelDiagnostic(msg locales.Messages, err *protocol.ModelError) string {
	if err == nil {
		return ""
	}
	var reason string
	switch classifyModelIssue(err) {
	case issueNetwork:
		reason = msg.RunReasonNetwork()
	case issueTimeout:
		reason = msg.RunReasonTimeout()
	case issueRateLimit:
		reason = msg.RunReasonRateLimit()
	case issueAuth:
		reason = msg.RunReasonAuth()
	case issueContext:
		reason = msg.RunReasonContext()
	case issueCancelled:
		reason = msg.RunReasonCancelled()
	case issueServer:
		reason = msg.RunReasonServer()
	}
	if err.StatusCode < 400 || err.StatusCode > 599 {
		return reason
	}
	status := msg.RunReasonHTTP(strconv.Itoa(err.StatusCode))
	if reason == "" {
		return status
	}
	return reason + " (" + status + ")"
}

// providerDetail 返回 provider 给出的错误原文。
//
// 分类文案只说下一步做什么；原文才说明真正的原因（参数错、模型名不存在、余额不足）。
// 只别掉换行和连续空白：控制字符会让渲染错乱，其余原样保留。
func providerDetail(err *protocol.ModelError) string {
	if err == nil {
		return ""
	}
	return strings.Join(strings.Fields(err.Message), " ")
}

func failedRunHeadline(msg locales.Messages, run *timeline.Run, canResume bool) string {
	if run.RunError != nil {
		switch run.RunError.Kind {
		case "no_model_configured":
			return msg.RunFailureConfigureModel()
		case "session_model_unavailable":
			return msg.RunFailureChooseModel()
		}
	}
	switch classifyModelIssue(run.Error) {
	case issueNetwork:
		return msg.RunFailureCheckConnection()
	case issueAuth:
		return msg.RunFailureCheckCredentials()
	case issueContext:
		return msg.RunFailureShortenContext()
	}
	if canResume {
		return msg.RunFailed()
	}
	return msg.RunFailureNextStep()
}

func failedRunStatus(c *ui.Context, theme Theme, run *timeline.Run, blocked, pending bool, resume func()) {
	msg := locales.In(c.Locale())
	if pending {
		runNotice(c, theme, runRetryIcon, false, func() {
			ui.Text(c, msg.RunResumePending()).Role(ui.RoleStatus).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		})
		return
	}
	runNotice(c, theme, runFailureIcon, true, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, failedRunHeadline(msg, run, resume != nil)).Grow(1).MinWidth(0).Bold().FontSize(metaFontSize).TextColor(nrgba(theme.Text))
			if resume != nil {
				button := quietAction(c, theme, msg.ActionResume(), !blocked).Shrink(0).Border(1, nrgba(theme.Border))
				button.Children(func() {
					ui.Text(c, msg.ActionResume()).FontSize(metaFontSize).SingleLine().TextColor(nrgba(theme.Text))
				})
				button.OnClick(resume)
			}
		})
		if detail := modelDiagnostic(msg, run.Error); detail != "" {
			runNoticeDetail(c, theme, detail)
		}
		// provider 原文放在最后：分类文案先给怎么做，原文再说到底为什么。
		if detail := providerDetail(run.Error); detail != "" {
			runNoticeProviderDetail(c, theme, msg, detail)
		}
		if resume != nil {
			runNoticeDetail(c, theme, msg.RunResumeHint())
		}
	})
}

// runNotice 共用紧凑的状态排版，不在消息末尾另加一张卡片。
//
// 图标占一个固定行宽的槽：首行文字行高随字号变，直接用固定 margin 推
// 会在不同字号下偏上或偏下；容器对齐首行后由图标自身居中对齐。
func runNotice(c *ui.Context, theme Theme, icon *ui.SVG, failed bool, content func()) {
	ink := theme.TextMuted
	if failed {
		ink = theme.Danger
	}
	ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Start).Children(func() {
		// 与首行文字同高的一条占位行，图标在其中垂直居中。
		ui.Box(c).Shrink(0).Height(metaFontSize * noticeLineHeight).Width(16).
			Role(ui.RoleNone).Center().Children(func() {
			ui.Icon(c, icon).Size(16, 16).Shrink(0).Role(ui.RoleNone).TextColor(nrgba(ink))
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(content)
	})
}

// noticeLineHeight 是状态提示首行的行高倍数，与正文一致。
const noticeLineHeight float32 = 1.6

func runNoticeDetail(c *ui.Context, theme Theme, text string) {
	ui.Text(c, text).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
}

// runNoticeProviderDetail 展示 provider 原文。
//
// 默认只给两行，超出时给一个展开入口：原文可达数百字，
// 不限制会把后续消息挤出视口，但直接截掉又可能丢掉真正的错误。
func runNoticeProviderDetail(c *ui.Context, theme Theme, msg locales.Messages, text string) {
	root := ui.Column(c).FillWidth().Gap(2)
	open := ui.Local(root, "provider-detail", func() bool { return false })
	root.Children(func() {
		line := ui.Text(c, text).Selectable().FillWidth().FontSize(hintFontSize).
			TextColor(nrgba(theme.TextMuted))
		if !*open {
			line.MaxLines(2).Ellipsis("…")
		}
		if !line.Truncated() || *open {
			if *open {
				ui.Row(c).FillWidth().Justify(ui.Start).Children(func() {
					if quietTextAction(c, theme, msg.ActionCollapseError(), true).Clicked() {
						*open = false
					}
				})
			}
			return
		}
		ui.Row(c).FillWidth().Justify(ui.Start).Children(func() {
			if quietTextAction(c, theme, msg.ActionExpandError(), true).Clicked() {
				*open = true
			}
		})
	})
}

func (s *Screen) resumePending() bool {
	control := s.app.Control()
	return control != nil && control.ResumePending(s.app.Timeline().Run())
}

// 取消通知对执行者也会关闭 CanControl，不能据此显示另一个客户端在处理。
func observingChat(run *timeline.Run, interaction *timeline.Interaction) bool {
	if interaction != nil {
		return !interaction.CanReply
	}
	return run.Active() && !run.CanControl && run.State != protocol.AgentRunCancelling && run.State != protocol.AgentRunRetrying
}

func runStatusFailed(run *timeline.Run) bool {
	return run != nil && run.State == protocol.AgentRunFailed
}

// 继续是当前连接和会话上的能力，不是上一帧失败行绑定的可重放指令。
func (s *Screen) resumeTarget(run *timeline.Run) (string, *timeline.Controller) {
	a := s.app
	hello := a.Hello()
	if !runStatusFailed(run) || run.ID == "" || !run.ResumeAvailable ||
		a.Status() != app.StatusReady || hello == nil || !hello.Catalog.HasMethod(protocol.MethodAgentResumeRun) {
		return "", nil
	}
	id, control, tl := a.CurrentSessionID(), a.Control(), a.Timeline()
	if id == "" || control == nil || tl.Run() != run || tl.Interaction() != nil {
		return "", nil
	}
	return id, control
}
