package app

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alanchenchen/suna-app/internal/fakeruntime"
	"github.com/alanchenchen/suna-app/internal/protocol"
)

func TestConnectInitializesConfig(t *testing.T) {
	for _, tc := range []struct {
		name      string
		omitGet   bool
		wantKnown bool
	}{
		{name: "unknown when capability is absent", omitGet: true},
		{name: "confirmed no models", wantKnown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := fakeruntime.New(t)
			// Runtime 将没有模型的 nil slice 序列化为 models:null。
			server.SetConfig(protocol.ConfigParams{Locale: "en", GuardMode: "smart"})
			if tc.omitGet {
				server.OmitConfigGet()
			}
			a := New()
			t.Cleanup(func() { _ = a.Close() })
			a.SetEndpointForTest(server.Endpoint())
			if got := a.Config(); got != nil {
				t.Fatalf("Config() before Connect = %+v, want unknown", got)
			}
			ready := make(chan *protocol.ConfigParams, 1)
			a.SetOnChange(func() {
				if a.Status() == StatusReady {
					select {
					case ready <- a.Config():
					default:
					}
				}
			})
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			if err := a.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			if err := a.Connect(ctx); err != nil {
				t.Fatal(err)
			}
			var readyConfig *protocol.ConfigParams
			select {
			case readyConfig = <-ready:
			default:
				t.Fatal("Connect did not notify ready")
			}
			if got := a.Config(); got != readyConfig || (got != nil) != tc.wantKnown || (got != nil && (len(got.Models) != 0 || got.Locale != "en")) {
				t.Fatalf("Config() at ready = %+v, after Connect = %+v, want known=%v", readyConfig, got, tc.wantKnown)
			}
			want := []string{protocol.MethodRuntimeHello}
			if !tc.omitGet {
				want = append(want, protocol.MethodConfigGet)
			}
			if got := server.Calls(); !slices.Equal(got, want) {
				t.Fatalf("startup RPCs = %v, want %v", got, want)
			}
		})
	}
}

func TestConnectDoesNotOverwriteInFlightConfigPush(t *testing.T) {
	server := fakeruntime.New(t)
	server.PushConfigDuringNextGet(protocol.ConfigParams{Locale: "en"})
	a := connectFake(t, server)
	if got := a.Config(); got == nil || got.ActiveModel != "" || len(got.Models) != 0 || got.Locale != "en" {
		t.Fatalf("Config() = %+v, want pushed config (not stale config.get result)", got)
	}
	// 发布后相同连接的推送应该直接替换 App 缓存并通知消费者。
	updated := make(chan *protocol.ConfigParams, 1)
	a.SetOnChange(func() {
		select {
		case updated <- a.Config():
		default:
		}
	})
	model := protocol.ConfigModel{Provider: "example-provider", Model: "next-model"}
	server.Push(protocol.NotifyConfigState, protocol.ConfigParams{Models: []protocol.ConfigModel{model}, ActiveModel: model.Ref()})
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	select {
	case got := <-updated:
		if got == nil || got.ActiveModel != model.Ref() || len(got.Models) != 1 {
			t.Fatalf("Config() after live push = %+v, want %s", got, model.Ref())
		}
	case <-ctx.Done():
		t.Fatal("config.state did not notify after Connect")
	}
}

func TestConnectConfigReadFailureIsNotAnEmptyConfig(t *testing.T) {
	server := fakeruntime.New(t)
	server.FailNext(protocol.MethodConfigGet, "config read failed")
	a := New()
	a.SetEndpointForTest(server.Endpoint())
	t.Cleanup(func() { _ = a.Close() })
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if err := a.Connect(ctx); err == nil || !strings.Contains(err.Error(), "config.get") {
		t.Fatalf("Connect error = %v, want config.get failure", err)
	}
	if a.Status() != StatusFailed || a.Config() != nil || a.Sessions() != nil {
		t.Fatalf("failed attempt was published: status=%s, config=%+v", a.Status(), a.Config())
	}
	if err := server.WaitForConnCount(ctx, 0); err != nil {
		t.Fatal(err)
	}
	if err := a.Connect(ctx); err != nil {
		t.Fatal(err)
	}
	if got := a.Config(); got == nil || len(got.Models) == 0 {
		t.Fatalf("Config() after retry = %+v, want configured Runtime", got)
	}
}

func TestConnectDoesNotPersistConfig(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "SUNA_HOME"} {
		t.Setenv(key, home)
	}
	server := fakeruntime.New(t)
	a := connectFake(t, server)
	if got := a.Config(); got == nil || got.ActiveModel == "" {
		t.Fatalf("Config() = %+v, want loaded Runtime config", got)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(home)
	if err != nil || len(entries) != 0 {
		t.Fatalf("App wrote to the profile while loading config: entries=%v, err=%v", entries, err)
	}
	fresh := New()
	defer fresh.Close()
	if got := fresh.Config(); got != nil {
		t.Fatalf("new App initialized without Runtime: %+v", got)
	}
}

func TestDecodeConnectionConfigRejectsIncompletePayload(t *testing.T) {
	for _, raw := range []string{`null`, `{}`, `{"active_model":""}`, `{"models":[]}`, `{"models":{},"active_model":""}`} {
		if cfg, err := decodeConnectionConfig([]byte(raw)); err == nil || cfg != nil {
			t.Errorf("decode %s = %+v, %v; want no config and an error", raw, cfg, err)
		}
	}
}
