package a8_test

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	_ "github.com/chenhg5/cc-connect/agent/antigravity"
	_ "github.com/chenhg5/cc-connect/agent/codex"
	_ "github.com/chenhg5/cc-connect/agent/copilot"
	_ "github.com/chenhg5/cc-connect/agent/gemini"
	_ "github.com/chenhg5/cc-connect/agent/iflow"
	_ "github.com/chenhg5/cc-connect/agent/kimi"
	_ "github.com/chenhg5/cc-connect/agent/qoder"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
	_ "github.com/chenhg5/cc-connect/platform/feishu"
	_ "github.com/chenhg5/cc-connect/platform/qq"
	_ "github.com/chenhg5/cc-connect/platform/telegram"
	_ "github.com/chenhg5/cc-connect/platform/weixin"
)

// Use real adapter constructors but never start a platform network connection
// or a model turn. Kimi may probe the local placeholder with --help.
func nativeChannelEnvelope(t *testing.T, agent, exe string) a8.Envelope {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"HOME", "USERPROFILE", "CODEX_HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(name, root)
	}
	bin := filepath.Join(root, "本地 工具", exe+".exe")
	if err := os.MkdirAll(filepath.Dir(bin), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bin, []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
		t.Fatal(err)
	}
	return a8.Envelope{
		Control: strings.Repeat("x", 32), Binary: bin, StateDir: root,
		User: "123456789", Token: "123456:" + strings.Repeat("x", 32),
		Active: a8.Profile{
			ID: "0123456789abcdef", Label: "本机助手", Dir: t.TempDir(), Agent: agent,
			NativeFirst: true, Auth: "existing",
			// A switch from a managed profile must not carry over its secrets or catalog.
			Base: "https://old.invalid/v1", Key: "obsolete-test-only", Models: "obsolete-model",
			Channels: []a8.Channel{
				{Enabled: true, Type: "feishu", Users: "ou_test", Disabled: "version", Options: `{"app_id":"mock","app_secret":"mock","allow_from":"*","a8":true,"admin_from":"*"}`},
				{Enabled: true, Type: "qq", Users: "874125", Disabled: "model", Options: `{"ws_url":"ws://127.0.0.1:1","allow_from":"*"}`},
				{Enabled: true, Type: "weixin", Users: "wx_test", Disabled: "history", Options: `{"token":"local-fake","allow_from":"*"}`},
			},
		},
	}
}

func applyNativeChannels(t *testing.T, x a8.Envelope) config.ProjectConfig {
	t.Helper()
	cfg := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := x.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	return cfg.Projects[0]
}

// Replace the IO boundary only. Engine.ReceiveMessage still checks the actual
// project restrictions and the platform-specific policy from the envelope.
type nativeChannelSink struct {
	core.Platform
	replies []string
}

func (s *nativeChannelSink) Reply(_ context.Context, _ any, text string) error {
	s.replies = append(s.replies, text)
	return nil
}
func (s *nativeChannelSink) Send(ctx context.Context, dst any, text string) error {
	return s.Reply(ctx, dst, text)
}
func (s *nativeChannelSink) Stop() error { return nil }

func TestA8NativeChannels(t *testing.T) {
	for _, off := range []bool{false, true} {
		name := "four"
		if off {
			name = "telegram-off"
		}
		t.Run(name, func(t *testing.T) {
			x := nativeChannelEnvelope(t, "codex", "codex")
			x.FullAllowed = true // single-platform grants must not cross into shared profiles
			want := map[string]string{"telegram": x.User, "feishu": "ou_test", "qq": "874125", "weixin": "wx_test"}
			x.Active.TelegramOff = off
			if off {
				x.Token, x.User = "", ""
				delete(want, "telegram")
			}
			project := applyNativeChannels(t, x)
			if !x.Active.HasChannel() || len(project.Platforms) != len(want) {
				t.Fatal("wrong enabled platform count")
			}
			ag, err := core.CreateAgent(project.Agent.Type, project.Agent.Options)
			if err != nil {
				t.Fatal(err)
			}
			var platforms []core.Platform
			seen := map[string]bool{}
			for _, pc := range project.Platforms {
				opts := maps.Clone(pc.Options)
				if seen[pc.Type] || want[pc.Type] == "" || opts["allow_from"] != want[pc.Type] || opts["admin_from"] != nil || opts["a8_full_allowed"] == true {
					t.Fatalf("%s has duplicate or incorrect access policy", pc.Type)
				}
				seen[pc.Type] = true
				if (opts["a8"] == true) != (pc.Type == "telegram") {
					t.Fatal("Telegram UI escaped its platform")
				}
				delete(opts, "a8_policy_disabled")
				p, err := core.CreatePlatform(pc.Type, opts)
				if err != nil {
					t.Fatal(err)
				}
				if p.Name() != pc.Type {
					t.Fatal("unexpected platform identity")
				}
				platforms = append(platforms, &nativeChannelSink{Platform: p})
			}
			e := core.NewEngine(project.Name, ag, platforms, filepath.Join(x.StateDir, "sessions.json"), core.LangChinese)
			defer func() {
				if err := e.Stop(); err != nil {
					t.Error(err)
				}
			}()
			e.SetDisabledCommands(project.DisabledCommands)
			for i, p := range platforms {
				options := project.Platforms[i].Options
				disabled, _ := options["a8_policy_disabled"].(string)
				e.SetPlatformAccess(p, options["allow_from"].(string), disabled)
			}
			for _, p := range platforms {
				sink := p.(*nativeChannelSink)
				for _, user := range []string{"", "123456789", "ou_test", "874125", "wx_test", "stranger"} {
					sink.replies = nil
					e.ReceiveMessage(p, &core.Message{Platform: p.Name(), UserID: user, SessionKey: p.Name() + ":" + user, Content: "/version"})
					if user != want[p.Name()] {
						if len(sink.replies) > 0 {
							t.Fatalf("%s accepted another platform identity", p.Name())
						}
						continue
					}
					if len(sink.replies) != 1 || strings.Contains(sink.replies[0], "已被禁用") != (p.Name() == "feishu") {
						t.Fatalf("%s owner or per-platform command policy mismatch", p.Name())
					}
				}
			}
		})
	}
}

func TestA8NativeAdapterDefaults(t *testing.T) {
	for _, tc := range []struct{ agent, exe, mode string }{
		{"codex", "codex", "suggest"}, {"gemini", "gemini", "default"}, {"copilot", "copilot", "default"},
		{"kimi", "kimi", "plan"}, {"qoder", "qodercli", "default"}, {"iflow", "iflow", "default"}, {"antigravity", "agy", "default"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			x := nativeChannelEnvelope(t, tc.agent, tc.exe)
			if !x.Active.PreferLocal() {
				t.Fatal("native preference lost")
			}
			if tc.agent != "codex" && a8.NativeAdapters[tc.agent].Command != tc.exe {
				t.Fatal("launcher command mismatch")
			}
			project := applyNativeChannels(t, x)
			a := project.Agent
			opts := a.Options
			if a.Type != tc.agent || len(a.Providers) > 0 || len(project.Platforms) != 4 || opts["work_dir"] != x.Active.Dir || opts["model"] != "" || opts["a8"] != true {
				t.Fatal("invalid existing agent configuration")
			}
			for _, key := range []string{"provider", "env", "api_key", "base_url", "apiKey", "models", "extra_args"} {
				if _, ok := opts[key]; ok {
					t.Fatalf("unexpected native override %s", key)
				}
			}
			if !slices.Equal(opts["cmd"].([]string), []string{x.Binary}) || opts["mode"] != tc.mode || tc.agent == "codex" && opts["backend"] != "app_server" {
				t.Fatal("unexpected command, backend or initial mode")
			}
			for _, cmd := range []string{"mode", "shell", "exec", "provider", "config"} {
				if !slices.Contains(project.DisabledCommands, cmd) {
					t.Fatalf("missing command restriction %s", cmd)
				}
			}
			ag, err := core.CreateAgent(a.Type, opts)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := ag.Stop(); err != nil {
					t.Error(err)
				}
			}()
			if mode, ok := ag.(interface{ GetMode() string }); !ok || mode.GetMode() != tc.mode {
				t.Fatal("adapter normalized away its safe mode")
			}
			if tc.agent != "codex" {
				for _, auth := range []string{"custom", "official"} {
					p := x.Active
					p.Auth = auth
					if p.PreferLocal() || p.ValidateAPI() == nil {
						t.Fatal("managed credentials accepted by native-only adapter")
					}
				}
			}
		})
	}
}

func TestA8NativeChannelRejections(t *testing.T) {
	x := nativeChannelEnvelope(t, "codex", "codex")
	reject := func(x a8.Envelope) {
		t.Helper()
		cfg := config.Config{Projects: []config.ProjectConfig{{}}}
		if err := x.Apply(&cfg); err == nil {
			t.Fatal("accepted invalid platform configuration")
		}
	}
	x.User = ""
	reject(x)
	x.Active.TelegramOff = true
	x.Active.Channels[0].Users = "*"
	reject(x)
	x.Active.Channels[0].Enabled = false
	x.Active.Channels[1].Enabled = false
	x.Active.Channels[2].Enabled = false
	if x.Active.HasChannel() {
		t.Fatal("all channels disabled")
	}
	reject(x)
}

func TestA8NativeNodeEntry(t *testing.T) {
	for _, tc := range []struct{ agent, entry string }{
		{"gemini", "@google/gemini-cli/bundle/gemini.js"},
		{"iflow", "@iflow-ai/iflow-cli/bundle/entry.js"},
		{"qoder", "@qoder-ai/qodercli/bundle/qodercli.js"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			x := nativeChannelEnvelope(t, tc.agent, "node")
			entry := filepath.Join(x.StateDir, "npm 目录", "node_modules", tc.entry)
			x.Prefix = []string{entry}
			a := applyNativeChannels(t, x).Agent
			if !slices.Equal(a.Options["cmd"].([]string), []string{x.Binary, entry}) {
				t.Fatal("native script arguments changed")
			}
			for _, args := range [][]string{nil, {filepath.Base(entry)}, {filepath.Join(x.StateDir, filepath.Base(entry))}, {entry, "--extra"}} {
				x.Prefix = args
				cfg := config.Config{Projects: []config.ProjectConfig{{}}}
				if err := x.Apply(&cfg); err == nil {
					t.Fatal("accepted invalid native script")
				}
			}
		})
	}
}
