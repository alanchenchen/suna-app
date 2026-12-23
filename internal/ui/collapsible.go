package ui

import (
	"github.com/egoist/mygo/ui"
)

// collapsible 把 App 持有的展开状态接到 MyGo 的折叠原语上。
//
// open 是当前状态；onToggle 把点击（含 Enter/Space）后的新状态写回调用方。
// trigger 配置并返回 Trigger 元素，panel 构建展开内容。面板由原语驱动，
// 留在布局里随进度伸缩，收起时下方内容连续上移而不是跳变；箭头随 progress 旋转。
//
// 原语的绑定与动画状态存在 Trigger 节点上，跨帧复用同一 Key 的节点即可连续动画；
// 状态回流由 onToggle 回写，下一帧以外部状态为准重建。
func collapsible(c *ui.Context, open bool, onToggle func(bool), trigger func(ui.Element, bool, float32) ui.Element, panel func()) {
	bound := open
	parts := ui.CollapsibleBase(c, &bound)
	// 输入已在 CollapsibleBase 返回时应用，bound 是本帧点击后的最新状态。
	progress := parts.Progress()
	triggerEl := trigger(parts.Trigger, bound, progress)
	if panel != nil {
		if panelEl := parts.Panel(panel); panelEl != (ui.Element{}) {
			triggerEl.Controls(panelEl)
		}
	}
	if bound != open {
		onToggle(bound)
	}
}

// collapsibleField 直接绑定持久字段的地址，展开状态由调用方持有。
func collapsibleField(c *ui.Context, open *bool, trigger func(ui.Element, bool, float32) ui.Element, panel func()) {
	parts := ui.CollapsibleBase(c, open)
	progress := parts.Progress()
	triggerEl := trigger(parts.Trigger, *open, progress)
	if panel != nil {
		if panelEl := parts.Panel(panel); panelEl != (ui.Element{}) {
			triggerEl.Controls(panelEl)
		}
	}
}

// disclosureChevronProgress 画出随折叠进度旋转的箭头：收起指右、展开指下。
//
// 用 SVG 而不是 Painter.Line：紧凑行里手画线可能不足一像素，整条会消失。
func disclosureChevronProgress(c *ui.Context, theme Theme, progress float32) {
	ui.Box(c).Role(ui.RoleNone).Size(12, 12).Shrink(0).Children(func() {
		ui.Icon(c, chevronRightIcon).Role(ui.RoleNone).Size(12, 12).TextColor(nrgba(theme.TextMuted)).Rotate(90 * progress)
	})
}
