package ui

import (
	"image/color"
	"image/png"
	"os"
	"testing"

	"github.com/alanchenchen/suna-app/internal/app"
	"github.com/alanchenchen/suna-app/internal/protocol"
	"github.com/egoist/mygo/ui"
)

// 渲染快照用于人工检查视觉：go test -run TestSnapshot -v 会写出 PNG。
//
// 这些测试不断言像素，只产出可查看的图；它们把 App 状态预置成 ready，
// 以便渲染对话界面而不是状态页。
func TestSnapshotEmpty(t *testing.T) {
	a := readyApp()
	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-empty-light.png", screen.View, 720, 860)
}

func TestSnapshotEmptyDark(t *testing.T) {
	a := readyApp()
	screen := NewScreen(a, DarkTheme())
	renderPNG(t, "snap-empty-dark.png", screen.View, 720, 860)
}

// 有消息的状态：用户 + 助手 + 工具折叠行。
func TestSnapshotConversation(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1", CWD: "/Users/me", Status: protocol.SessionStatusIdle},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: "帮我看看这个项目的构建为什么失败", Kind: protocol.SnapshotKindText},
			{Role: "assistant", Content: "我检查了构建配置，问题在于 **构建步骤中没有生成本地化代码**。\n\n补上生成步骤后，`go build ./...` 已通过。", Kind: protocol.SnapshotKindText},
			{Role: "assistant", Kind: protocol.SnapshotKindText, ObservedTools: []protocol.SnapshotToolLabel{
				// Runtime 写的是 completed/failed/cancelled，不是 done。
				{Name: "readfile", Intent: "读取构建脚本", Status: "completed"},
				{Name: "exec", Intent: "运行测试", Status: "completed"},
			}},
		},
	})
	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-conversation-light.png", screen.View, 720, 860)
}

// 带 Guard 决策卡的状态。
func TestSnapshotGuard(t *testing.T) {
	a := readyApp()
	a.Timeline().RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1", CWD: "/Users/me", Status: protocol.SessionStatusRunning},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Content: "发布这个包", Kind: protocol.SnapshotKindText},
		},
	})
	a.Timeline().HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentGuardConfirm,
		Params: []byte(`{"id":"g1","tool":"exec","params":{"command":"npm publish"},"reason":"禁止发布 npm 包","can_reply":true}`),
	})
	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-guard-light.png", screen.View, 720, 860)
}

// 未安装 Runtime 的状态页。
func TestSnapshotNotInstalled(t *testing.T) {
	a := app.New()
	a.SetStatusForPreview(app.StatusNotInstalled, &app.Failure{
		Status:  app.StatusNotInstalled,
		Message: "runtime is not installed",
	})
	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-notinstalled-light.png", screen.View, 720, 860)
}

// 带思考、工具与耗时的完整一轮。
func TestSnapshotRound(t *testing.T) {
	a := readyApp()
	tl := a.Timeline()
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifySessionUserMessage,
		Params: []byte(`{"message_id":"u1","parts":[{"type":"text","text":"帮我看看这个项目的构建为什么失败"}]}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentDelta,
		Params: []byte(`{"run_id":"r1","kind":"reasoning","content":"先看构建脚本的调用顺序，再确认依赖链。"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentToolStart,
		Params: []byte(`{"id":"t1","tool":"readfile","intent":"读取构建脚本"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentToolEnd,
		Params: []byte(`{"id":"t1","tool":"readfile","result":"ok"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentToolStart,
		Params: []byte(`{"id":"t2","tool":"exec","intent":"运行测试"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentToolEnd,
		Params: []byte(`{"id":"t2","tool":"exec","result":"ok"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentDelta,
		Params: []byte(`{"run_id":"r1","kind":"assistant","content":"问题在于 **执行顺序**：` + "`stage-frontend.sh`" + ` 在 ` + "`pnpm build`" + ` 之前就跑了。\n\n修复后构建通过。"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentRun,
		Params: []byte(`{"run_id":"r1","state":"done"}`),
	})

	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-round-light.png", screen.View, 720, 860)
}

// 带用量与压缩状态的完整一轮。
func TestSnapshotUsage(t *testing.T) {
	a := readyApp()
	tl := a.Timeline()
	tl.Reset("s1")
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifySessionUserMessage,
		Params: []byte(`{"message_id":"u1","parts":[{"type":"text","text":"帮我看看这个项目的构建为什么失败"}]}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentDelta,
		Params: []byte(`{"run_id":"r1","kind":"assistant","content":"问题在于 **执行顺序**：` + "`stage-frontend.sh`" + ` 在 ` + "`pnpm build`" + ` 之前就跑了。修复后构建通过。"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentUsage,
		Params: []byte(`{"run_id":"r1","input_tokens":12400,"output_tokens":320,"context_tokens":12400,"context_window":200000}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifyAgentRun,
		Params: []byte(`{"run_id":"r1","state":"done"}`),
	})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifySessionCompactState,
		Params: []byte(`{"session_id":"s1","compact_id":"c1","state":"applied","result":{"before_tokens":180000,"after_tokens":130000,"context_window":200000}}`),
	})

	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-usage-light.png", screen.View, 720, 860)
}

// readyApp 构造一个状态为 ready 的 App，用于渲染对话界面。
func readyApp() *app.App {
	a := app.New()
	a.SetStatusForPreview(app.StatusReady, nil)
	return a
}

// renderPNG 用无窗口 Tester 渲染一帧并写出 PNG。
func renderPNG(t *testing.T, name string, view func(*ui.Context), w, h int) {
	t.Helper()
	tester := ui.NewTester(view, w, h)
	// 与截图内容同一语言：不设的话产品文案会与示例对话中英混排。
	tester.SetLocale(shotLocale())
	// 多跑几帧：滚动到底需要先测量内容高度（MaxY），
	// 首帧测不出来，第二帧才能应用 ScrollTo。
	for i := 0; i < 4; i++ {
		tester.Frame()
	}

	// 默认只验证渲染不报错，不写文件：每次跑测试都在仓库里
	// 生成 PNG 是残留。需要看图时用 SNAPSHOT=1 显式开启。
	if os.Getenv("SNAPSHOT") == "" {
		if len(tester.Texts()) == 0 {
			t.Fatal("view rendered no text")
		}
		return
	}

	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, tester.Image()); err != nil {
		t.Fatal(err)
	}
	t.Logf("wrote %s (%d texts)", name, len(tester.Texts()))
}

// 带图片预览的用户消息。
func TestSnapshotImageMessage(t *testing.T) {
	a := readyApp()
	tl := a.Timeline()
	// 用临时生成的真实 PNG：引用不存在的文件只会渲染占位提示，测不到预览路径。
	sample, _ := composerTestPNG(t, "sample.png", color.RGBA{R: 120, G: 100, B: 180, A: 255})
	tl.HandleNotification(protocol.Notification{
		Method: protocol.NotifySessionUserMessage,
		Params: []byte(`{"message_id":"u1","parts":[{"type":"text","text":"看看这张图"}]}`),
	})
	// 直接构造一条 media 摘要消息，验证预览路径。
	tl.RestoreSnapshot(&protocol.SessionSnapshot{
		Session: protocol.SessionInfo{ID: "s1"},
		Messages: []protocol.SnapshotMessage{
			{Role: "user", Kind: protocol.SnapshotKindMedia,
				Content: "[image: sample.png, image/png, 2.1KB, source=" + sample + "]\n看看这张图"},
		},
	})

	screen := NewScreen(a, LightTheme())
	renderPNG(t, "snap-image-light.png", screen.View, 720, 860)
}
