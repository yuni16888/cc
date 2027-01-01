package a8_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/agent/codex"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
)

// Exercise the file format used by CC Switch's key-based Codex presets.
// The switcher, Telegram HTTP and model endpoint are fixtures. The Telegram
// adapter, Engine, Codex app-server and its local conversation store are real.
func TestA8TelegramCCSwitch(t *testing.T) {
	if os.Getenv("A8_TEST_TELEGRAM_CLI") != "1" {
		t.Skip("requires Linux Codex CLI and A8_TEST_TELEGRAM_CLI=1")
	}
	checkTelegramAgent(t, "ccswitch")
}

const (
	nativeTGModel    = "gpt-5.3-codex"
	nativeTGPhrase   = "mobile-model-proof"
	nativeTGResponse = "切换后回复验证成功"
)

func nativeSwitchFixture(t *testing.T, x *a8.Envelope, home, endpoint, key string) {
	t.Helper()
	// Never use an existing provider, keyring or default HTTP proxy.
	if !strings.HasPrefix(endpoint, "http://127.0.0.1:") || home != os.Getenv("HOME") || home != os.Getenv("CODEX_HOME") {
		t.Fatal("expected a local test server and an isolated Codex home")
	}
	for _, name := range []string{"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "http_proxy", "https_proxy", "all_proxy"} {
		t.Setenv(name, "http://127.0.0.1:1")
	}
	t.Setenv("no_proxy", "127.0.0.1,localhost")
	nativeHome := filepath.Join(home, ".codex")
	if err := os.Mkdir(nativeHome, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", nativeHome)
	x.Active.Auth = "existing"
	x.Active.Base, x.Active.Key, x.Active.Model = "", "", ""
	settings := fmt.Sprintf(`model_provider = "custom"
model = %q
cli_auth_credentials_store = "file"
check_for_update_on_startup = false
[model_providers.custom]
name = "CC Switch test"
base_url = %q
wire_api = "responses"
requires_openai_auth = true
[analytics]
enabled = false
`, nativeTGModel, endpoint+"/v1")
	for file, want := range map[string]string{
		"auth.json":   fmt.Sprintf(`{"OPENAI_API_KEY":%q}`, key),
		"config.toml": settings,
	} {
		p := filepath.Join(nativeHome, file)
		if err := os.WriteFile(p, []byte(want), 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if got, err := os.ReadFile(p); err != nil || string(got) != want {
				t.Errorf("native %s changed during original or switched model turn", file)
			}
		})
	}
}

// Select a genuine, different inline button. Do not assume a fixed model
// catalog, order or callback encoding across Codex versions.
func otherNativeModel(t *testing.T, markup string) string {
	t.Helper()
	var buttons struct {
		Rows [][]struct {
			Text string
			Data string `json:"callback_data"`
		} `json:"inline_keyboard"`
	}
	if err := json.Unmarshal([]byte(markup), &buttons); err != nil {
		t.Fatal(err)
	}
	for _, row := range buttons.Rows {
		for _, button := range row {
			if strings.HasPrefix(button.Data, "cmd:/a8m pick ") && button.Text != nativeTGModel && !strings.HasPrefix(button.Text, "✓ ") {
				return button.Text
			}
		}
	}
	t.Fatal("no alternate Codex model on the Telegram menu")
	return ""
}

// Keep every optional Codex capability and return the real, unwrapped session.
// The observer is local to this test and cannot influence the idle timer.
type handoffCodex struct {
	*codex.Agent
	starts chan handoffStart
}

type handoffStart struct {
	session  core.AgentSession
	resumeID string
}

func (a *handoffCodex) StartSession(ctx context.Context, id string) (core.AgentSession, error) {
	s, err := a.Agent.StartSession(ctx, id)
	if err == nil {
		select {
		case a.starts <- handoffStart{s, id}:
		default:
		}
	}
	return s, err
}

func waitNativeHandoff(t *testing.T, e *core.Engine, s *core.Session, starts <-chan handoffStart) string {
	t.Helper()
	var first handoffStart
	select {
	case first = <-starts:
	default:
		t.Fatal("first Codex session was not observed")
	}
	thread := s.GetAgentSessionID()
	if first.resumeID != "" || thread == "" || first.session.CurrentSessionID() != thread || !first.session.Alive() || len(e.ActiveSessionKeys()) != 1 {
		t.Fatal("expected a live, fresh Codex thread at end of first turn")
	}
	// Do not issue any model/menu command while waiting: switching models
	// can itself trigger a close and would mask an inoperative idle timer.
	deadline := time.NewTimer(20 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(50 * time.Millisecond)
	defer poll.Stop()
	began := time.Now()
	for first.session.Alive() || len(e.ActiveSessionKeys()) != 0 {
		select {
		case <-deadline.C:
			t.Fatal("Codex session remained open after the handoff deadline")
		case <-poll.C:
		}
	}
	if s.GetAgentSessionID() != thread || s.HistoryLen() != 2 {
		t.Fatal("idle handoff reset the saved thread or transcript")
	}
	t.Logf("Codex handoff completed after %s, before any model callback", time.Since(began).Round(time.Millisecond))
	return thread
}
