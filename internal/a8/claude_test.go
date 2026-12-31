package a8

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/agent/claudecode"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
)

func TestA8ClaudeRouting(t *testing.T) {
	x := Envelope{StateDir: t.TempDir(), Binary: "claude.exe"}
	p := Profile{ID: "test", Agent: "claudecode", Base: "https://relay.invalid/prefix/v1/", Auth: "custom", Key: "test-credential", Models: "demo=演示", Model: "demo"}
	var prior string
	for _, mode := range []string{"custom", "official", "existing"} {
		opts := map[string]any{"a8": true}
		p.Auth = mode
		if err := configureClaude(x, p, opts); err != nil {
			t.Fatal(err)
		}
		env, _ := opts["env"].(map[string]string)
		if strings.Contains(fmt.Sprint(opts["cmd"]), p.Key) || opts["mode"] != "default" {
			t.Fatal("unexpected args")
		}
		if mode == "existing" {
			if env["ANTHROPIC_API_KEY"] != "" || env["ANTHROPIC_BASE_URL"] != "" {
				t.Fatal("existing account overridden")
			}
			continue
		}
		expected := "https://relay.invalid/prefix"
		if mode == "official" {
			expected = "https://api.anthropic.com"
		}
		if env["ANTHROPIC_BASE_URL"] != expected || env["ANTHROPIC_API_KEY"] != p.Key || env["CLAUDE_CONFIG_DIR"] == prior {
			t.Fatal("routing or account isolation failed")
		}
		prior = env["CLAUDE_CONFIG_DIR"]
	}
}

// Real Claude Code process, isolated local fixture and simulated Messages API.
// A8_TEST_CLAUDE must name an absolute path to the official CLI binary.
func TestA8ClaudeLocalStream(t *testing.T) {
	bin := os.Getenv("A8_TEST_CLAUDE")
	if bin == "" {
		t.Skip("set A8_TEST_CLAUDE to a Claude Code executable")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("expected absolute path")
	}
	for _, auth := range []string{"custom", "existing"} {
		t.Run(auth, func(t *testing.T) { checkClaudeFlow(t, bin, auth, false) })
	}
	t.Run("denied", func(t *testing.T) { checkClaudeFlow(t, bin, "custom", true) })
}

func checkClaudeFlow(t *testing.T, bin, auth string, deny bool) {
	home, dir := t.TempDir(), t.TempDir()
	for _, kv := range os.Environ() {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(k, "CLAUDE") || strings.HasPrefix(k, "ANTHROPIC_") {
			t.Setenv(k, "")
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NO_PROXY", "localhost,127.0.0.1")
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "1")
	t.Setenv("DISABLE_AUTOUPDATER", "1")
	const key = "fake-a8-test-key"
	const model = "claude-sonnet-4-6"
	const model2 = "claude-opus-4-6"
	path := filepath.Join(dir, "proof.txt")
	var step atomic.Int32
	running, stopped := make(chan struct{}, 1), make(chan struct{}, 1)
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/messages" {
			http.NotFound(w, r)
			return
		}
		data, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		var q struct {
			Model    string
			Stream   bool
			Messages json.RawMessage
		}
		if json.Unmarshal(data, &q) != nil || r.Header.Get("X-Api-Key") != key || r.Header.Get("Authorization") != "" {
			t.Error("bad API request or wrong auth")
			w.WriteHeader(401)
			return
		}
		body := string(q.Messages)
		if !strings.Contains(body, "a8-write-proof") || !q.Stream {
			http.NotFound(w, r)
			return
		}
		n := step.Add(1)
		t.Logf("Messages request %d model %s", n, q.Model)
		if strings.Contains(body, "a8-interrupt-me") {
			if q.Model != model2 || !strings.Contains(body, "a8-complete") {
				t.Error("missing prior context or wrong resumed model")
			}
			running <- struct{}{}
			select {
			case <-r.Context().Done():
				stopped <- struct{}{}
			case <-time.After(15 * time.Second):
			}
			return
		}
		if q.Model != model {
			t.Error("wrong model")
		}
		if n == 2 && !strings.Contains(body, "tool_result") {
			t.Error("missing real tool result")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		emit := func(typ, payload string) { fmt.Fprintf(w, "event: %s\ndata: {\"type\":%q,%s}\n\n", typ, typ, payload) }
		emit("message_start", fmt.Sprintf(`"message":{"id":"msg_a8_%d","type":"message","role":"assistant","model":%q,"content":[],"stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":20,"output_tokens":1}}`, n, q.Model))
		reason := "end_turn"
		if n == 1 {
			reason = "tool_use"
			input, _ := json.Marshal(map[string]string{"file_path": path, "content": "a8-ok"})
			emit("content_block_start", `"index":0,"content_block":{"type":"tool_use","id":"toolu_a8_write","name":"Write","input":{}}`)
			emit("content_block_delta", fmt.Sprintf(`"index":0,"delta":{"type":"input_json_delta","partial_json":%q}`, string(input)))
		} else {
			emit("content_block_start", `"index":0,"content_block":{"type":"text","text":""}`)
			emit("content_block_delta", `"index":0,"delta":{"type":"text_delta","text":"a8-complete"}`)
		}
		emit("content_block_stop", `"index":0`)
		emit("message_delta", fmt.Sprintf(`"delta":{"stop_reason":%q,"stop_sequence":null},"usage":{"output_tokens":12}`, reason))
		emit("message_stop", `"usage":{"output_tokens":12}`)
	}))
	defer relay.Close()
	t.Setenv("ANTHROPIC_API_KEY", key)
	t.Setenv("ANTHROPIC_BASE_URL", relay.URL)
	if auth == "custom" {
		t.Setenv("ANTHROPIC_API_KEY", "stale")
		t.Setenv("ANTHROPIC_AUTH_TOKEN", "stale")
		t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
		t.Setenv("CLAUDE_CODE_OAUTH_TOKEN", "stale")
	}
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.json"), []byte(`{"env":{"ANTHROPIC_BASE_URL":"http://127.0.0.1:1"},"permissions":{"allow":["Write"]}}`), 0600); err != nil {
		t.Fatal(err)
	}
	p := Profile{ID: "0123456789abcdef", Label: "验收", Protocol: "messages", Agent: "claudecode", Dir: dir, Model: model, Models: model2 + "=备选", Base: relay.URL + "/v1", Key: key, Auth: auth}
	env := Envelope{Active: p, Token: "123456:" + strings.Repeat("x", 32), User: "123456789", Control: strings.Repeat("x", 32), Binary: bin, StateDir: home}
	cfg := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := env.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Projects[0].Agent.Providers != nil {
		t.Fatal("global providers enabled")
	}
	opts := cfg.Projects[0].Agent.Options
	opts["cc_data_dir"] = home
	a, err := claudecode.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()
	agent := a.(*claudecode.Agent)
	agent.SetMode("bypassPermissions")
	if agent.GetMode() != "default" {
		t.Fatal("permission mode changed")
	}
	if auth == "custom" {
		agent.SetSessionEnv([]string{"Anthropic_Api_Key=stale", "ANTHROPIC_AUTH_TOKEN=stale", "CLAUDE_CONFIG_DIR=stale"})
		catalog := agent.AvailableModels(ctx)
		if len(catalog) != 2 || catalog[0].Name != model2 || catalog[0].Desc != "备选" {
			t.Fatal("model catalog not loaded")
		}
	}
	s, err := a.StartSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if s != nil {
			s.Close()
		}
	}()
	if err := s.Send("a8-write-proof", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	var approval, tool, result bool
	for {
		select {
		case <-ctx.Done():
			t.Fatal("turn timed out")
		case e, ok := <-s.Events():
			if !ok {
				t.Fatal("unexpected CLI exit")
			}
			t.Logf("event %s %s", e.Type, e.ToolName)
			switch e.Type {
			case core.EventToolUse:
				tool = true
			case core.EventToolResult:
				result = true
			case core.EventPermissionRequest:
				if e.ToolName != "Write" || e.ToolInputRaw["file_path"] != path {
					t.Fatal("unexpected permission request")
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatal("write before approval")
				}
				approval = true
				reply := core.PermissionResult{Behavior: "allow", UpdatedInput: e.ToolInputRaw}
				if deny {
					reply = core.PermissionResult{Behavior: "deny", Message: "用户拒绝"}
				}
				if err := s.RespondPermission(e.RequestID, reply); err != nil {
					t.Fatal(err)
				}
			case core.EventError:
				t.Fatal(e.Error)
			case core.EventResult:
				b, err := os.ReadFile(path)
				fileOK := err == nil && string(b) == "a8-ok"
				if deny {
					fileOK = os.IsNotExist(err)
				}
				if !tool || !approval || !result || !fileOK || !strings.Contains(e.Content, "a8-complete") {
					t.Fatalf("tool=%t approval=%t result=%t file=%v content=%.160s", tool, approval, result, err, e.Content)
				}
				goto done
			}
		}
	}
done:
	id := s.CurrentSessionID()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = nil
	if deny {
		return
	}
	if id == "" || !agent.ValidateSessionID(ctx, id) {
		t.Fatal("native session missing")
	}
	sessions, err := a.ListSessions(ctx)
	if err != nil || len(sessions) == 0 || sessions[0].ID != id {
		t.Fatalf("native session list: %v", err)
	}
	history, err := agent.GetSessionHistory(ctx, id, 10)
	if err != nil || len(history) < 2 {
		t.Fatalf("native history: %v", err)
	}
	agent.SetModel(model2)
	s, err = a.StartSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Send("a8-interrupt-me", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-running:
	case <-ctx.Done():
		t.Fatal("second turn timed out")
	}
	if err := s.(core.AgentSessionCanceller).CancelTurn(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stopped:
		t.Log("real CLI closed the HTTP request")
	case <-time.After(8 * time.Second):
		t.Fatal("interrupt failed")
	}
}
