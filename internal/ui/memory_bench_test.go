package ui

import (
	"bytes"
	"image"
	"image/png"
	"testing"

	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/egoist/mygo/ui"
)

// 长会话用合成历史；只测 App，不启动 Runtime 或模型。
func BenchmarkChatFrame(b *testing.B) {
	for _, mode := range []string{"idle", "streaming"} {
		b.Run(mode, func(b *testing.B) {
			a := readyApp()
			tl := a.Timeline()
			msgs := make([]protocol.SnapshotMessage, 3000)
			for i := range msgs {
				msgs[i] = protocol.SnapshotMessage{Role: "assistant", Content: "A representative line of conversation."}
			}
			tl.RestoreSnapshot(&protocol.SessionSnapshot{Messages: msgs})
			view := NewScreen(a, LightTheme())
			tt := ui.NewTesterWith(view.View, 720, 860, ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}})
			delta := protocol.Notification{Method: protocol.NotifyAgentDelta, Params: []byte(`{"kind":"assistant","content":"a"}`)}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "streaming" {
					tl.HandleNotification(delta)
				}
				tt.Frame()
			}
		})
	}
}

func BenchmarkDraftImageFrame(b *testing.B) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1600, 1200))); err != nil {
		b.Fatal(err)
	}
	composer := NewComposer()
	composer.addImages([]attachment{{Data: buf.Bytes(), Name: "fixture.png", Ext: ".png"}})
	tt := ui.NewTester(func(c *ui.Context) { composer.attachmentChips(c, LightTheme()) }, 320, 160)
	b.ReportAllocs()
	for b.Loop() {
		tt.Frame()
	}
}
