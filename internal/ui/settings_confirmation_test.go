package ui

import (
	"slices"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/alanchenchen/suna-app/locales"
	myui "github.com/egoist/mygo/ui"
)

func TestSettingsMemoryConfirmation(t *testing.T) {
	for _, clear := range []bool{false, true} {
		name := "delete"
		method := protocol.MethodMemoryDelete
		openLabel, confirmLabel := locales.ActionDelete(), locales.MemoryConfirmDelete()
		message := locales.MemoryDeleteConfirm()
		if clear {
			name, method = "clear", protocol.MethodMemoryClear
			openLabel, confirmLabel = locales.MemoryClear(), locales.MemoryConfirmClear()
			message = locales.MemoryClearConfirm()
		}
		t.Run(name, func(t *testing.T) {
			a, server := connectFake(t)
			items := []protocol.MemoryItem{{ID: "memory-1", Content: "A treasured memory", Tags: []string{"one"}}}
			a.HandleMemoryState(protocol.MemoryListResult{Memories: items})
			s := NewSettings(a)
			s.tab, s.resourcesFor = SettingsAdvanced, a.Hello()
			updates := make(chan func(), 4)
			s.BindWindow(func(apply func()) { updates <- apply })
			t.Cleanup(s.Close)
			tester := myui.NewTester(s.View, 600, 800)
			count := func() int {
				return len(slices.DeleteFunc(server.Calls(), func(call string) bool { return call != method }))
			}
			workspaceClick(t, tester, openLabel)
			workspaceText(t, tester, message)
			if !clear {
				workspaceText(t, tester, items[0].Content)
			}
			if count() != 0 {
				t.Fatal("destructive request before confirmation")
			}
			workspaceClick(t, tester, locales.ActionCancel())
			if count() != 0 {
				t.Fatal("cancel sent a destructive request")
			}
			workspaceClick(t, tester, openLabel)
			tester.Key(0, myui.KeyEscape)
			if count() != 0 {
				t.Fatal("escape sent a destructive request")
			}

			// Incoming changes invalidate the exact snapshot the user was shown.
			workspaceClick(t, tester, openLabel)
			changed := []protocol.MemoryItem{{ID: "memory-1", Content: "Changed elsewhere", Tags: []string{"one"}}}
			if clear {
				changed = append(changed, protocol.MemoryItem{ID: "memory-2", Content: "New memory"})
			}
			a.HandleMemoryState(protocol.MemoryListResult{Memories: changed})
			tester.Frame()
			if tester.HasText(message) || count() != 0 {
				t.Fatal("stale confirmation remained or sent request")
			}
			workspaceText(t, tester, locales.MemoryConfirmationStale())

			// Identical text with a new ID must not inherit the old approval.
			workspaceClick(t, tester, openLabel)
			replacement := []protocol.MemoryItem{{ID: "replacement", Content: "Changed elsewhere", Tags: []string{"one"}}}
			a.HandleMemoryState(protocol.MemoryListResult{Memories: replacement})
			tester.Frame()
			if tester.HasText(message) || count() != 0 {
				t.Fatal("replacement inherited a stale confirmation")
			}

			// A failed request is shown only after the queued UI update is applied.
			server.FailNext(method, "memory rejected")
			workspaceClick(t, tester, openLabel)
			workspaceClick(t, tester, confirmLabel)
			apply := nextWizardUpdate(t, updates)
			if s.err != "" {
				t.Fatalf("worker changed UI error before dispatch: %q", s.err)
			}
			apply()
			tester.Frame()
			workspaceText(t, tester, "memory rejected")
			if count() != 1 {
				t.Fatalf("failed request count = %d", count())
			}

			workspaceClick(t, tester, openLabel)
			workspaceClick(t, tester, confirmLabel)
			nextWizardUpdate(t, updates)()
			tester.Frame()
			if count() != 2 {
				t.Fatalf("confirmed request count = %d", count())
			}
			workspaceText(t, tester, locales.SettingsNoMemory())
		})
	}
}
