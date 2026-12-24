package ui

import (
	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/internal/session"
	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

// A proposal captures both the visible selection and the connection; approval
// cannot be transferred to a newly selected chat or a reconnected runtime.
type chatConfirmation struct {
	open                  bool
	clear                 bool
	id, selectedID, label string
	// cwd 是提议时看到的工作目录：标题可能是自动截取的，只有目录能区分
	// 两个同名会话。cwd 在创建后不可变，不需要参与有效性校验。
	cwd   string
	store *session.Store
	hello *protocol.HelloResult
}

func (s *Screen) chatActionReady() bool {
	return !s.composer.busy() && !s.composer.stagedChat && !s.app.Starting() && !s.resumePending() && !s.updater.blocksNewWork() &&
		!s.status.runtimeUpdateInProgress() && s.app.Status() == app.StatusReady &&
		s.app.Sessions() != nil && s.app.CurrentSessionID() != "" &&
		!s.app.Timeline().Run().Active() && s.app.Timeline().Interaction() == nil
}

func (s *Screen) chatActionControls(c *ui.Context, theme Theme) {
	msg := locales.In(c.Locale())
	ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Role(ui.RoleGroup).Label(msg.ChatActions()).Children(func() {
		s.modelButton(c, theme)
		id := s.app.CurrentSessionID()
		if s.composer.stagedChat || id == "" {
			return
		}
		ui.Spacer(c).Grow(1)
		hello, tl := s.app.Hello(), s.app.Timeline()
		state := tl.Compact()
		// 压缩入口在 ··· 菜单；这里只决定提示文案是否出现。
		supportCompact := hello != nil && hello.Catalog.HasMethod(protocol.MethodSessionCompact) && hello.Catalog.HasNotification(protocol.NotifySessionCompactState)
		width, _ := c.Size()
		narrow := width-s.sidebarLayout < 660
		usageSummary(c.Key("context:"+id), theme, tl.LatestUsage(), state, supportCompact, narrow)
		more := quietGlyphAction(c.Key("chat-more:"+id), theme, "···", msg.ActionChatMore(), true).Shrink(0)
		more.PopoverMenuButton(func(m *ui.Menu) {
			// 压缩不可逆，放在菜单里需要两次点击，不会滑到就触发。
			if supportCompact {
				if m.Item(msg.ActionCompactManually()).Disabled(!s.chatActionReady() || compactBlocking(state)).Chosen() {
					s.compact()
				}
				m.Separator()
			}
			if m.Item(msg.ActionClearCurrent()).Danger().Disabled(!s.canClearCurrent()).Chosen() {
				s.requestChatConfirmation(true, id)
			}
		}, ui.PopoverMenuButtonOptions{At: ui.AnchorTopEnd, Self: ui.AnchorBottomEnd})
	})
}

func (s *Screen) canClearCurrent() bool {
	return s.chatActionReady() && s.app.CanClearChat(s.app.CurrentSessionID())
}

func (s *Screen) requestChatConfirmation(clear bool, id string) {
	if s.chatConfirm.open || s.composer.busy() || s.app.Starting() || s.status.runtimeUpdateInProgress() || s.app.Status() != app.StatusReady {
		return
	}
	store := s.app.Sessions()
	if store == nil || s.app.Hello() == nil || id == "" {
		return
	}
	info, ok := store.Lookup(id)
	selected := store.CurrentID()
	if !ok || (clear && (id != selected || !s.canClearCurrent())) ||
		(!clear && (id == selected || info.Status != protocol.SessionStatusIdle || info.ClientCount != 0)) {
		return
	}
	label := sessionLabel(info)
	if label == "" {
		label = id
	}
	s.chatConfirm = chatConfirmation{open: true, clear: clear, id: id, selectedID: selected, label: label, cwd: info.CWD, store: store, hello: s.app.Hello()}
	s.app.NotifyChange()
}

func (s *Screen) chatConfirmationValid() bool {
	p := s.chatConfirm
	if !p.open || s.composer.busy() || s.app.Starting() || s.status.runtimeUpdateInProgress() || s.app.Status() != app.StatusReady ||
		s.app.Sessions() != p.store || s.app.Hello() != p.hello || p.store.CurrentID() != p.selectedID {
		return false
	}
	info, ok := p.store.Lookup(p.id)
	label := sessionLabel(info)
	if label == "" {
		label = p.id
	}
	if !ok || label != p.label {
		return false
	}
	if p.clear {
		return p.id == p.selectedID && s.canClearCurrent()
	}
	return p.id != p.selectedID && info.Status == protocol.SessionStatusIdle && info.ClientCount == 0
}

func (s *Screen) commitChatConfirmation() {
	if !s.chatConfirmationValid() {
		s.chatConfirm = chatConfirmation{}
		return
	}
	p := s.chatConfirm
	s.chatConfirm = chatConfirmation{}
	c := s.composer
	c.startAction(s.app.NotifyChange, func() func() {
		ctx := contextWithTimeout()
		defer ctx.cancel()
		if p.clear {
			previous, err := s.app.ClearChatTarget(ctx.ctx, p.store, p.id)
			if err != nil {
				return func() { s.showToast(locales.ErrorClear() + err.Error()) }
			}
			return func() {
				// 只继承可在首发前编辑的选项；不带旧会话 ID、标题、草稿或附件。
				c.Clear()
				delete(c.chatDrafts, p.id)
				c.stagedChat, c.focus = true, true
				c.createdSessionID = ""
				s.newChatCWD, s.newChatModelRef = previous.CWD, previous.ModelRef
			}
		}
		if err := s.app.DeleteChatTarget(ctx.ctx, p.store, p.selectedID, p.id); err != nil {
			return func() { s.showToast(locales.ErrorDelete() + err.Error()) }
		}
		return func() { delete(c.chatDrafts, p.id) }
	})
}

func (s *Screen) confirmChatAction(c *ui.Context, theme Theme) {
	p := &s.chatConfirm
	if !p.open {
		return
	}
	if !s.chatConfirmationValid() {
		s.chatConfirm = chatConfirmation{}
		return
	}
	modalDialog(c, &p.open, func() {
		message := locales.ChatDeleteConfirm()
		label := locales.ActionDelete()
		if p.clear {
			message = locales.ChatClearConfirm()
			label = locales.ChatConfirmClear()
		}
		ui.Text(c, message).Width(340).FontSize(bodyFontSize).TextColor(nrgba(theme.Text))
		ui.Text(c, p.label).Width(340).FontSize(metaFontSize).TextColor(nrgba(theme.TextMuted))
		// 标题常常是首条消息截取的，两个聊天可能同名；目录是用户能对上号的那一项。
		if p.cwd != "" {
			ui.Text(c, displayCWD(p.cwd)).Width(340).FontSize(hintFontSize).TextColor(nrgba(theme.TextFaint)).SingleLine().Ellipsis("…")
		}
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Children(func() {
			actionCursor(ui.Button(c, locales.ActionCancel()), true).AutoFocus().OnClick(func() { s.chatConfirm = chatConfirmation{} })
			actionCursor(ui.PrimaryButton(c, label), true).OnClick(s.commitChatConfirmation)
		})
	}).Label(func() string {
		if p.clear {
			return locales.ActionClearCurrent()
		}
		return locales.ActionDelete()
	}())
}
