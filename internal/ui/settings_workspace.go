package ui

import (
	"context"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// workspaceEditor 保存用户尚未确认的建议，不保存 Runtime 配置的副本。
type workspaceEditor struct {
	pick     func(current string) (string, error)
	picking  bool
	confirm  bool
	hello    *protocol.HelloResult
	from, to string
}

func pickWorkspaceDirectory(current string) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Parent:      mygo.FocusedWindow(),
		Title:       locales.SettingsWorkspace(),
		DefaultPath: current,
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (s *Settings) configUnavailable() string {
	switch s.app.Status() {
	case app.StatusReady:
		return ""
	case app.StatusNotInstalled:
		return locales.StatusRuntimeRequired()
	case app.StatusIncompatible:
		return locales.StatusIncompatible()
	case app.StatusConnecting:
		return locales.StatusConnecting()
	case app.StatusFailed:
		return locales.StatusConnectFailed()
	default:
		return locales.StatusDisconnected()
	}
}

// workspaceField 绘制安全边界：一行可点的目录，加选择/禁用。
//
// 「禁用」不是置空：它把边界设为关闭，Runtime 不再把工具限制在任何目录内。
func (s *Settings) workspaceField(c *ui.Context, theme Theme, config *protocol.ConfigParams) {
	msg := locales.In(c.Locale())
	ui.Column(c).FillWidth().Gap(8).Children(func() {
		ui.Text(c, msg.SettingsWorkspace()).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, msg.SettingsWorkspaceHint()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextMuted))
		if status := s.configUnavailable(); status != "" {
			ui.Text(c, status).FillWidth().TextColor(nrgba(theme.TextMuted))
			return
		}
		hello := s.app.Hello()
		if hello == nil || !hello.Catalog.HasMethod(protocol.MethodConfigGet) || config == nil {
			ui.Text(c, msg.SettingsWorkspaceUnsupported()).FillWidth().TextColor(nrgba(theme.TextMuted))
			return
		}
		current := config.Workspace
		writable := hello.Catalog.HasMethod(protocol.MethodConfigSet)
		blocked := s.busy || s.workspace.picking || s.update == nil || !writable

		// 目录本身就是一个按钮：点它选目录，不必先找「选择」按钮。
		label := current
		if label == "" {
			label = msg.SettingsWorkspaceDisabled()
		}
		row := ui.ButtonBase(c).FillWidth().Gap(10).Padding(10, 12).Radius(8).
			Border(1, nrgba(theme.Border)).AlignItems(ui.Center).
			Role(ui.RoleButton).Label(msg.CwdPick()).Cursor(ui.CursorPointer)
		if blocked {
			row.Disabled(true)
		} else {
			row.OnClick(func() { s.chooseWorkspace(hello, current) })
		}
		row.Children(func() {
			ui.Icon(c, windowFolderIcon).Role(ui.RoleNone).Size(16, 16).Shrink(0).TextColor(nrgba(theme.TextMuted))
			ui.Text(c, label).Grow(1).MinWidth(0).SingleLine().Ellipsis("…").
				FontSize(metaFontSize).TextColor(nrgba(theme.Text))
			ui.Text(c, msg.CwdPick()).FontSize(hintFontSize).TextColor(nrgba(theme.Accent))
		})

		if current != "" {
			ui.Text(c, msg.SettingsWorkspaceDisableHint()).FillWidth().FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint))
			// Column 默认拉伸子元素；不靠左会让「禁用」撑满整行并居中。
			quietTextAction(c, theme, msg.ActionDisable(), !blocked).AlignSelf(ui.Start).
				OnClick(func() { s.proposeWorkspace(hello, current, "") })
		}
	})
}

func (s *Settings) chooseWorkspace(hello *protocol.HelloResult, current string) {
	if s.closed || s.busy || s.workspace.picking {
		return
	}
	// 选择器可能在主线程等待期间继续处理事件；返回后用原快照检查是否过期。
	s.workspace.picking = true
	chosen, err := s.workspace.pick(current)
	s.workspace.picking = false
	if s.closed {
		return
	}
	if err != nil {
		s.err = err.Error()
		return
	}
	// 取消绝不能走关闭边界的分支。
	if chosen != "" {
		s.proposeWorkspace(hello, current, chosen)
	}
}

func (s *Settings) proposeWorkspace(hello *protocol.HelloResult, from, to string) {
	if s.closed || s.busy || from == to {
		return
	}
	s.err = ""
	s.workspace.hello, s.workspace.from, s.workspace.to = hello, from, to
	s.workspace.confirm = true
}

func (s *Settings) invalidateWorkspaceProposal(config *protocol.ConfigParams) {
	w := &s.workspace
	if w.confirm && (s.app.Status() != app.StatusReady || w.hello != s.app.Hello() || config == nil || config.Workspace != w.from) {
		w.confirm = false
		s.err = locales.SettingsWorkspaceSaveError()
	}
}

func (s *Settings) confirmWorkspace(c *ui.Context, theme Theme) {
	w := &s.workspace
	if !w.confirm {
		return
	}
	ui.Modal(c, &w.confirm, func() {
		message := locales.SettingsWorkspaceConfirm()
		if w.to == "" {
			message = locales.SettingsWorkspaceClearConfirm()
		}
		ui.Text(c, message).Width(340).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		path := w.to
		if path == "" {
			path = w.from
		}
		ui.Text(c, path).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			actionCursor(ui.Button(c, locales.ActionCancel()).AutoFocus(), true).OnClick(func() { w.confirm = false })
			actionCursor(ui.PrimaryButton(c, locales.ActionContinue()), true).OnClick(func() {
				if !w.confirm {
					return
				}
				w.confirm = false
				s.saveWorkspace(w.hello, w.from, w.to)
			})
		})
	}).Label(locales.SettingsWorkspace())
}

func (s *Settings) saveWorkspace(hello *protocol.HelloResult, from, to string) {
	s.run(func(ctx context.Context) func() {
		err := s.app.SetWorkspace(ctx, hello, from, to)
		return func() {
			if err != nil {
				s.err = locales.SettingsWorkspaceSaveError() + " " + err.Error()
			} else {
				s.saved = true
			}
		}
	})
}
