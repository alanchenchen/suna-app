package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// formatTokens 把 token 数格式化成 12k / 200k / 1M。
//
// k/M 是 token 计数的通用写法，不随 locale 变化。
func formatTokens(n int) string { return tokens(n, false) }

// formatTokensPrecise 保留一位小数，用于缓存命中这类需要精度的数字。
func formatTokensPrecise(n int) string { return tokens(n, true) }

func tokens(n int, precise bool) string {
	switch {
	case n <= 0:
		return "0"
	case n < 1000:
		return fmt.Sprintf("%d", n)
	case n < 1_000_000:
		value := float64(n) / 1000
		if precise || value < 10 {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", value), ".0") + "k"
		}
		return fmt.Sprintf("%.0fk", value)
	}
	return strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/1_000_000), ".0") + "M"
}

func cacheHitLabel(msg locales.Messages, u timeline.Usage) string {
	if !u.CacheReadKnown || u.InputTokens <= 0 || u.CacheReadTokens < 0 || u.CacheReadTokens > u.InputTokens {
		return "—"
	}
	percent := 100 * float64(u.CacheReadTokens) / float64(u.InputTokens)
	return msg.UsageCacheHitValue(cachePercentLabel(percent, u.CacheReadTokens, u.InputTokens), formatTokensPrecise(u.CacheReadTokens))
}

// cachePercentLabel 把命中率写成百分比，并保留 <1% 与 >99% 的边界。
//
// 直接四舍五入会把“几乎全命中”和“完全命中”写成同一个数，
// 也会把“一点点命中”和“没命中”混为一谈。
func cachePercentLabel(percent float64, read, input int) string {
	label := fmt.Sprintf("%.0f%%", percent)
	if read > 0 && percent < 1 {
		return "<1%"
	}
	if read < input && percent > 99 {
		return ">99%"
	}
	return label
}

// 后台准备只出现在上下文入口，不影响输入；ready 也不改变用量。
func compactContextStatus(msg locales.Messages, state *protocol.CompactState) (short, detail string) {
	if state == nil || state.Wait != "" {
		return "", ""
	}
	switch state.State {
	case "preparing":
		return msg.CompactBackground(), msg.CompactBackgroundScope(compactScope(msg, state.Kind))
	case "ready":
		return "", msg.CompactReady()
	}
	return "", ""
}

func compactBlocking(state *protocol.CompactState) bool {
	return state != nil && (state.Wait == "manual" || state.Wait == "hard_limit") &&
		(state.State == "preparing" || state.State == "ready")
}

// compactWaitStatus 返回压缩等待提示，带已用时长。
//
// 没有时长时界面看起来像卡住了；用户只能去 TUI 确认还在跑。
// 与 TUI 一致：Runtime 上报的准备耗时 + 本地从收到起的时长。
func compactWaitStatus(c *ui.Context, msg locales.Messages, state *protocol.CompactState, receivedAt time.Time) string {
	label, ticking := compactWaitLabel(msg, state, receivedAt, c.Now())
	if ticking {
		// 每秒刷新一次，让用户看到确实在推进。
		c.After(time.Second)
	}
	return label
}

// compactWaitLabel 是 compactWaitStatus 的纯函数部分，便于测试。
// ticking 报告是否需要在下一帧刷新。
func compactWaitLabel(msg locales.Messages, state *protocol.CompactState, receivedAt, now time.Time) (label string, ticking bool) {
	if !compactBlocking(state) {
		return "", false
	}
	base := msg.CompactManualWait()
	if state.Wait != "manual" {
		base = msg.CompactWait()
	}
	elapsed := time.Duration(state.PrepareElapsedMs) * time.Millisecond
	if !receivedAt.IsZero() {
		elapsed += now.Sub(receivedAt)
	}
	// 不到一秒不显示时长：首帧的几微秒会写成 "<1 毫秒"，
	// 看上去像计时器坏了。
	if elapsed < time.Second {
		return base, elapsed > 0
	}
	return msg.CompactWaitElapsed(base, formatDuration(msg, elapsed)), true
}

func compactScope(msg locales.Messages, kind protocol.CompactKind) string {
	switch kind {
	case protocol.CompactKindTools:
		return msg.CompactScopeTools()
	case protocol.CompactKindHistory:
		return msg.CompactScopeHistory()
	case protocol.CompactKindMixed:
		return msg.CompactScopeMixed()
	default:
		return msg.CompactScopeGeneric()
	}
}

// compactRowLabel 只展示 Runtime 报告的采用范围和有效用量，不从 ready 或历史条目推断成果。
//
// 手动压缩的未采用、失败与取消也留一行：否则界面只会看到菜单重新可点。
func compactRowLabel(msg locales.Messages, state *protocol.CompactState) string {
	if state == nil {
		return ""
	}
	if state.State != "applied" {
		switch state.State {
		case "skipped":
			if state.Reason == "no_source" {
				return msg.CompactNoSource()
			}
			return msg.CompactUnchanged()
		case "failed":
			return msg.CompactFailed()
		case "cancelled":
			return msg.CompactCancelled()
		default:
			return ""
		}
	}
	parts := []string{msg.CompactAppliedScope(compactScope(msg, state.Kind))}
	if r := state.Result; r != nil && r.BeforeTokens > 0 && r.AfterTokens > 0 {
		if state.Wait == "manual" {
			parts = append(parts, formatTokens(r.BeforeTokens)+" → "+formatTokens(r.AfterTokens)+" tokens")
		}
		if r.BeforeTokens > r.AfterTokens {
			parts = append(parts, msg.CompactFreed(formatTokens(r.BeforeTokens-r.AfterTokens)))
		}
	}
	if state.Wait == "manual" && state.WaitElapsedMs > 0 {
		parts = append(parts, msg.CompactWaited(execDuration(msg, state.WaitElapsedMs)))
	}
	return strings.Join(parts, " · ")
}

func renderCompactRow(c *ui.Context, theme Theme, entry *timeline.Entry) {
	label := compactRowLabel(locales.In(c.Locale()), entry.Compact)
	if label == "" {
		return
	}
	ink := theme.TextMuted
	if entry.Compact != nil && entry.Compact.State == "failed" {
		ink = theme.Danger
	}
	ui.Row(c).Key(entry.ID).FillWidth().Padding(4, 0, 12, 0).Children(func() {
		ui.Text(c, label).FontSize(hintFontSize).TextColor(nrgba(ink))
	})
}

// turnInputLabel 把本轮计费输入与缓存命中写在一起。
//
// 输入是各次请求实际计费的总和，不是上下文大小：成本按它算。
// 缓存命中紧跟其后，一眼看出这笔输入里多少是省下的。
func turnInputLabel(msg locales.Messages, u timeline.Usage) string {
	total := formatTokens(u.TurnInputTokens)
	percent, ok := u.TurnCachePercent()
	if !ok {
		return total
	}
	return total + " · " + cachePercentLabel(percent, u.TurnCacheRead, u.TurnInputTokens) + " " + msg.UsageCacheHitShort()
}
