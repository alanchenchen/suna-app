package ui

import (
	"context"
	"strings"

	"github.com/alanchenchen/suna-app/locales"
	"github.com/egoist/mygo/ui"
)

func (w *ModelWizard) modelListAvailable() bool {
	saved, _ := w.savedProvider(strings.TrimSpace(w.providerID))
	return w.discoverySupported && !w.intent.NewProvider && saved.HasAPIKey && strings.TrimSpace(w.apiKey) == ""
}

func (w *ModelWizard) discover() {
	if w.busy != "" || w.closed || w.update == nil || !w.modelListAvailable() {
		return
	}
	id := strings.TrimSpace(w.providerID)
	if !w.providerUnchanged(id) {
		w.discoveryStarted = true
		w.err = locales.ModelConfigChanged()
		return
	}
	w.discoveryStarted, w.discovering, w.discoveryFailed = true, true, false
	w.discoveryMessage, w.lastToastErr = "", ""
	a, hello := w.app, w.hello
	w.run(locales.ModelDiscovering(), func(ctx context.Context) func() {
		models, err := a.DiscoverModelsAndWait(ctx, hello, id)
		return func() {
			w.discovering = false
			if !w.providerUnchanged(id) {
				w.err = locales.ModelConfigChanged()
				return
			}
			w.discovered, w.discoveryFailed = nil, err != nil
			if err != nil {
				w.discoveryMessage = locales.ModelDiscoverError()
				return
			}
			w.setDiscoveryCandidates(id, models)
		}
	})
}

func (w *ModelWizard) modelPicker(c *ui.Context) func() {
	msg := locales.In(c.Locale())
	label := msg.ModelId()
	if !w.modelListAvailable() {
		w.input(c, label, &w.modelID, msg.ModelSearchOrEnter())
		if !w.discoverySupported {
			w.message(c, msg.ModelDiscoverUnsupported(), false)
		} else {
			w.message(c, msg.ModelDiscoverNeedsSaved(), false)
		}
		return nil
	}
	ui.Text(c, label)
	var picker ui.ComboboxParts
	field := ui.Row(c).FillWidth().MinHeight(32).AlignItems(ui.Center).Radius(6).
		Background(nrgba(w.theme.SurfaceRaised)).Border(1, nrgba(w.theme.BorderStrong))
	field.Children(func() {
		picker = ui.ComboboxBase(c, &w.modelID)
		picker.Input.Label(label).Placeholder(msg.ModelSearchOrEnter()).AutoComplete(ui.AutoCompleteList).
			Grow(1).MinWidth(0).MinHeight(32).Padding(5, 9)
		if picker.Input.Focused() {
			field.Border(1, nrgba(w.theme.Accent))
		}
		toggle := quietAction(c, w.theme, msg.ModelSuggestions(), true).KeepFocus().Size(32, 30).Shrink(0).
			Padding(0).Center().Expanded(picker.Open()).Tooltip(msg.ModelSuggestions())
		toggle.Children(func() { dropdownChevron(c, w.theme.TextMuted) })
		if toggle.Clicked() {
			if picker.Open() {
				picker.SetOpen(false)
			} else {
				picker.Input.Focus()
				picker.SetOpen(true)
			}
		}
		// 打开时只请求一次；打字、上下键以及再次展开都复用同一份结果。
		if picker.Open() && !w.discoveryStarted {
			w.discover()
		}
		picker.Popup(func(panel ui.Element) {
			panel.Radius(8).Padding(4).Background(nrgba(w.theme.SurfaceRaised)).Border(1, nrgba(w.theme.BorderStrong)).Shadow(0, 4, 16, 0, nrgba(w.theme.Shadow))
			switch {
			case w.discovering:
				w.message(c, msg.ModelDiscovering(), false)
			case w.discoveryMessage != "":
				w.message(c, w.discoveryMessage, false)
			default:
				matches := w.discovered
				if picker.Filtering() {
					matches = filterModelIDs(matches, w.modelID)
				}
				if len(matches) == 0 {
					w.message(c, msg.ModelNoMatches(), false)
					return
				}
				ui.Scroll(c).FillWidth().MaxHeight(208).Children(func() {
					ui.Column(c).FillWidth().Children(func() {
						for _, id := range matches {
							item := picker.Item(id).Key(id).FillWidth().Padding(6, 8).Radius(5).Cursor(ui.CursorPointer).Tooltip(id).KeepFocus()
							item.OnClick(func() { w.modelID = id; picker.SetOpen(false) })
							if item.Highlighted() {
								item.Background(nrgba(w.theme.AccentSoft))
							}
							item.Label(id).Children(func() { ui.Text(c, id).Role(ui.RoleNone).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0) })
						}
					})
				})
			}
		})
	})
	if w.discoveryFailed && quietTextAction(c, w.theme, msg.ActionRetry(), true).Clicked() {
		w.discover()
	}
	// 外层滚动容器完成构建后，再读取已由 MyGo 分发的候选项点击。
	return func() {
		if id, ok := picker.Chosen(); ok {
			w.modelID = id
			c.Invalidate()
		}
	}
}

func filterModelIDs(ids []string, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return ids
	}
	var first, rest []string
	for _, id := range ids {
		value := strings.ToLower(id)
		if strings.HasPrefix(value, query) {
			first = append(first, id)
		} else if strings.Contains(value, query) {
			rest = append(rest, id)
		}
	}
	return append(first, rest...)
}
