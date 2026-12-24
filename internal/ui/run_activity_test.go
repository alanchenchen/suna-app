package ui

import (
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/timeline"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// 每个进行中的阶段都有对应图形与三句轮换文案；等用户决策的阶段不显示进度。
func TestRunActivityGlyphAndFlavor(t *testing.T) {
	msg := locales.In("en")
	for _, stage := range []timeline.Stage{
		timeline.StageWaitingModel, timeline.StageReasoning, timeline.StageReplying,
		timeline.StageTool, timeline.StageWaitingAfterTool, timeline.StageCompact, timeline.StageSkill,
	} {
		run := &timeline.Run{State: protocol.AgentRunRunning, Stage: stage, CanControl: true}
		c := &Composer{}
		tt := ui.NewTesterWith(func(ctx *ui.Context) {
			c.statusLine(ctx, LightTheme(), run, false)
		}, 620, 80, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
		tt.SetLocale("en")
		tt.Frame()
		label := stageLabel(stage, "")
		if _, ok := tt.AccessByRole(ui.RoleProgress, label); !ok {
			t.Fatalf("%s: no progress glyph labelled %q: %q", stage, label, tt.Texts())
		}
		flavors := stageFlavors(msg, stage)
		shown := false
		for _, f := range flavors {
			if f != "" && tt.HasText("· "+f) {
				shown = true
			}
		}
		if !shown {
			t.Fatalf("%s: no flavor line from %v in %q", stage, flavors, tt.Texts())
		}
	}
	// 未知阶段只有通用图形，不编造趣味文案。
	if got := stageFlavors(msg, ""); got != ([6]string{}) {
		t.Fatalf("unknown stage got flavors %q", got)
	}
	// 等用户决策的阶段只给一行文字，不转为进度图形。
	run := &timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageGuard, CanControl: true}
	tt := ui.NewTesterWith(func(ctx *ui.Context) { (&Composer{}).statusLine(ctx, LightTheme(), run, false) },
		620, 80, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
	tt.SetLocale("en")
	if _, ok := tt.AccessByRole(ui.RoleProgress, ""); ok {
		t.Fatalf("waiting guard showed a progress glyph: %q", tt.Texts())
	}
}

// 趣味文案按阶段起点每 4 秒轮换，并安排下一次刷新。
func TestRunActivityFlavorRotates(t *testing.T) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	run := &timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageReasoning, CanControl: true}
	run.StageStartedAt = start
	flavors := stageFlavors(locales.In("en"), timeline.StageReasoning)
	// 同一阶段起点下顺序固定（洗牌）；换句时按这个顺序轮换，并循环回到开头。
	order := flavorOrder(start, len(flavors))
	for i, tc := range []struct {
		after time.Duration
		want  int
	}{
		{0, 0},
		{statusFlavorEvery - time.Second, 0},
		{statusFlavorEvery, 1},
		{2 * statusFlavorEvery, 2},
		{time.Duration(len(flavors)) * statusFlavorEvery, 0},
	} {
		_ = i
		tt := ui.NewTesterWith(func(ctx *ui.Context) {
			if got := statusFlavor(ctx, locales.In("en"), timeline.StageReasoning, run); got != flavors[order[tc.want]] {
				t.Errorf("at %v: flavor %q, want %q", tc.after, got, flavors[order[tc.want]])
			}
		}, 200, 40, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Now: start.Add(tc.after)})
		tt.SetLocale("en")
		tt.Frame()
	}
	// 快照没有阶段起点：停在第一句，不用错误时间推算。
	snapshot := &timeline.Run{State: protocol.AgentRunRunning, Stage: timeline.StageReasoning, CanControl: true}
	tt := ui.NewTesterWith(func(ctx *ui.Context) {
		if got := statusFlavor(ctx, locales.In("en"), timeline.StageReasoning, snapshot); got != flavors[0] {
			t.Errorf("snapshot flavor = %q, want %q", got, flavors[0])
		}
	}, 200, 40, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}, Now: start.Add(5 * statusFlavorEvery)})
	tt.SetLocale("en")
	tt.Frame()
}
