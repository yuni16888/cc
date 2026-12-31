package a8

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestA8AssistantIsolation(t *testing.T) {
	dir := t.TempDir()
	x := Envelope{Binary: filepath.Join(dir, "agent.exe"), StateDir: t.TempDir()}
	for _, agent := range []string{"claudecode", "dsh"} {
		t.Run(agent, func(t *testing.T) {
			p := Profile{Agent: agent, Auth: "custom", ID: "0123456789abcdef", Dir: dir, Key: "dummy-not-in-argv", Model: "test-m", Base: "https://first.invalid/route"}
			p.Protocol = "responses"
			if p.ValidateAPI() == nil {
				t.Fatal("accepted wrong wire protocol")
			}
			p.Protocol = "chat"
			envName := "DSH_HOME"
			configure := configureDSH
			if agent == "claudecode" {
				p.Protocol = "messages"
				envName = "CLAUDE_CONFIG_DIR"
				configure = configureClaude
				if p.ResolveAuth().Base != "https://first.invalid/route/v1" {
					t.Fatal("missing versioned probe endpoint")
				}
			}
			launch := func() string {
				opts := map[string]any{}
				q := p.ResolveAuth()
				if err := q.ValidateAPI(); err != nil {
					t.Fatal(err)
				}
				if err := configure(x, q, opts); err != nil {
					t.Fatal(err)
				}
				for _, k := range []string{"args", "cmd"} {
					if a, ok := opts[k].([]string); ok && strings.Contains(strings.Join(a, " "), p.Key) {
						t.Fatal("credential in command")
					}
				}
				return opts["env"].(map[string]string)[envName]
			}
			first := launch()
			p.Base += "/"
			p.Key = "rotated-test-key"
			if first == "" || launch() != first {
				t.Fatal("lost state on key rotation")
			}
			p.Base = "https://second.invalid/route"
			second := launch()
			if first == second {
				t.Fatal("shared context across providers")
			}
			p.Auth = "official"
			if h := launch(); h == first || h == second || strings.Contains(p.ResolveAuth().Base, "invalid") {
				t.Fatal("official provider not isolated")
			}
		})
	}
}

func TestA8DesktopBridge(t *testing.T) {
	p := Profile{Agent: "dsh", Auth: "existing", UseDesktop: true, Dir: t.TempDir()}
	x := Envelope{StateDir: t.TempDir(), Binary: filepath.Join(p.Dir, "DeepSeek Harness.exe")}
	x.Prefix = []string{filepath.Join(p.Dir, "resources/app.asar/dsh/node_modules/@deepseek-ai/dsh-desktop-host/lib/cli.js")}
	opts := map[string]any{}
	if err := p.ValidateAPI(); err != nil {
		t.Fatal(err)
	}
	if err := configureDSH(x, p, opts); err != nil {
		t.Fatal(err)
	}
	cmd := opts["cmd"].([]string)
	env := opts["env"].(map[string]string)
	if len(cmd) != 3 || cmd[1] != "--expose-internals" || cmd[2] != x.Prefix[0] || env["ELECTRON_RUN_AS_NODE"] != "1" || env["DSH_PERMISSION_MODE"] != "read-only" {
		t.Fatal("desktop invocation or permission changed")
	}
	x.Prefix[0] = filepath.Join(p.Dir, "foreign.js")
	if configureDSH(x, p, opts) == nil {
		t.Fatal("unexpected desktop entry")
	}
	for _, p.Agent = range []string{"dsh", "codex", "opencode", "claudecode"} {
		p.Auth = "custom"
		if p.ValidateAPI() == nil {
			t.Fatal("accepted unrelated credentials")
		}
		p.Auth = "existing"
		if (p.ValidateAPI() == nil) != (p.Agent != "claudecode") {
			t.Fatal(p.Agent)
		}
	}
}
