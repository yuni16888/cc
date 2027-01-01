package a8_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

// A real, independent DSH headless process plays the computer side. A8
// starts a separate ACP process for every turn using the existing-login
// profile. No desktop UI or Telegram server is required. The model endpoint
// checks *what the agent sent it*, not just what appeared in A8's history.
func TestA8DSHHandoff(t *testing.T) {
	script := os.Getenv("A8_TEST_DSH")
	if script == "" {
		t.Skip("set A8_TEST_DSH to @deepseek-ai/dsh/lib/bin.js")
	}
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	dsh := filepath.Join(home, ".dsh")
	if err := os.MkdirAll(dsh, 0700); err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(key, "DEEPSEEK_") || strings.HasPrefix(key, "DSH_") {
			t.Setenv(key, "")
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("DSH_HOME", dsh)
	t.Setenv("DSH_TELEMETRY_DISABLED", "1")
	t.Setenv("DSH_PERMISSION_MODE", "read-only")
	t.Setenv("A8_DSH_TEST_KEY", "local-only")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Minute)
	defer cancel()

	turns := []struct {
		prompt, reply string
		prior         []int
	}{
		{"pc-alpha-167", "pc-answer-686", nil},
		{"bridge-beta-512", "beta-answer-713", nil},
		{"bridge-alpha-127", "alpha-answer-102", []int{0}},
		{"return-beta-679", "beta-again-468", []int{1}},
		{"computer-resume-285", "pc-again-299", []int{0, 2}},
		{"return-alpha-739", "alpha-done-155", []int{0, 2, 4}},
	}
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Model    string
			Stream   bool
			Messages []struct {
				Role    string
				Content json.RawMessage
			}
		}
		n := int(calls.Add(1)) - 1
		if n >= len(turns) || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer local-only" || json.NewDecoder(r.Body).Decode(&req) != nil || req.Model != "model-a" || !req.Stream {
			t.Errorf("unexpected DSH request %d: %s", n, r.URL.Path)
			http.Error(w, "unexpected", http.StatusBadRequest)
			return
		}
		var user, assistant strings.Builder
		for _, m := range req.Messages {
			switch m.Role {
			case "user":
				user.Write(m.Content)
			case "assistant":
				assistant.Write(m.Content)
			}
		}
		want := turns[n]
		for i, step := range turns {
			past := slices.Contains(want.prior, i)
			promptCount := strings.Count(user.String(), step.prompt)
			replyCount := strings.Count(assistant.String(), step.reply)
			if promptCount > 1 || replyCount > 1 || (promptCount == 1) != (past || n == i) || (replyCount == 1) != past {
				t.Errorf("request %d: incorrect context for turn %d, prompt count=%d reply count=%d", n, i, promptCount, replyCount)
			}
		}
		t.Logf("model request %d expects prior turns %v", n, want.prior)
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-1\",\"object\":\"chat.completion.chunk\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{\"role\":\"assistant\",\"content\":%q},\"finish_reason\":null}]}\n\ndata: {\"id\":\"chatcmpl-1\",\"object\":\"chat.completion.chunk\",\"model\":\"model-a\",\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n", want.reply)
	}))
	defer server.Close()
	patch := fmt.Sprintf(`[
        {"id":"session-title-llm","disabled":true},
        {"id":"session-log-deepseek","config":{"enabled":false}},
        {"id":"llm-pi-ai","config":{"providers":{"test-local":{"apiKeyEnv":"A8_DSH_TEST_KEY","api":"openai-completions","baseURL":%q,"models":[{"id":"model-a"}]}}}},
        {"id":"agent-default-model","config":{"provider":"test-local","model":"model-a"}}
    ]`, server.URL+"/v1")
	save := func(name, content string) {
		path := filepath.Join(dsh, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save("cordis.patch.yml", patch)
	save("profiles/acp/cordis.patch.yml", `[{"id":"acp","config":{"provider":"test-local","model":"model-a"}}]`)
	cfg := dshFixture(t, bin, script, "existing", "")
	project := cfg.Options["work_dir"].(string)
	computer := func(id string, n int) string {
		t.Helper()
		args := []string{script, "--profile", "headless", "--json"}
		if id != "" {
			args = append(args, "--session-id", id)
		}
		cmd := exec.CommandContext(ctx, bin, append(args, turns[n].prompt)...)
		cmd.Dir = project
		cmd.WaitDelay = 3 * time.Second
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("headless turn %d failed: %v", n, err)
		}
		for _, line := range bytes.Split(out, []byte("\n")) {
			var e struct{ Type, SessionID, Text string }
			if json.Unmarshal(line, &e) == nil && e.Type == "final" && e.Text == turns[n].reply && e.SessionID != "" && (id == "" || id == e.SessionID) {
				t.Logf("independent DSH PID %d, turn %d, ID %s", cmd.Process.Pid, n, e.SessionID)
				return e.SessionID
			}
		}
		t.Fatal("missing DSH final result or changed identity")
		return ""
	}
	a := computer("", 0)
	agent, err := core.CreateAgent(cfg.Type, cfg.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = agent.Stop() }()
	bridge := func(id string, n int) string {
		t.Helper()
		s, err := agent.StartSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := s.Close(); err != nil {
				t.Error(err)
			}
		}()
		got := s.CurrentSessionID()
		if got == "" || id != "" && got != id {
			t.Fatal("wrong DSH identity")
		}
		sent := make(chan error, 1)
		go func() { sent <- s.Send(turns[n].prompt, "1", nil, nil) }()
		var text strings.Builder
		for {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case err := <-sent:
				if err != nil {
					t.Fatal(err)
				}
			case ev, ok := <-s.Events():
				if !ok {
					t.Fatal("ACP closed before turn completed")
				}
				switch ev.Type {
				case core.EventText:
					text.WriteString(ev.Content)
				case core.EventError:
					t.Fatal(ev.Error)
				case core.EventPermissionRequest:
					t.Fatal("unexpected tool")
				case core.EventResult:
					if strings.TrimSpace(text.String()+ev.Content) != turns[n].reply || s.CurrentSessionID() != got {
						t.Fatal("missing DSH response or changed session")
					}
					t.Logf("A8 ACP turn %d, ID %s", n, got)
					return got
				}
			}
		}
	}
	b := bridge("", 1)
	if a == b {
		t.Fatal("new DSH session reused an older ID")
	}
	list, err := agent.ListSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, entry := range list {
		found[entry.ID] = true
	}
	if !found[a] || !found[b] {
		t.Fatal("missing headless or ACP session in native list")
	}
	bridge(a, 2)
	bridge(b, 3)
	computer(a, 4)
	bridge(a, 5)
	if int(calls.Load()) != len(turns) {
		t.Fatal("missing model request")
	}

	reader, ok := agent.(interface {
		A8DSHSnapshot(context.Context, string) ([]core.HistoryEntry, string, error)
	})
	if !ok {
		t.Fatal("missing DSH snapshot reader")
	}
	entries, status, err := reader.A8DSHSnapshot(ctx, a)
	if err != nil || status != "task_complete" || len(entries) != 4 {
		t.Fatalf("wrong DSH snapshot: %d messages, status=%q err=%v", len(entries), status, err)
	}
	for i, entry := range entries {
		turn := turns[4+i/2]
		role, body := "user", turn.prompt
		if i%2 != 0 {
			role, body = "assistant", turn.reply
		}
		if entry.Role != role || entry.Content != body {
			t.Fatalf("message %d must contain only the %s text for turn %d", i, role, 4+i/2)
		}
	}
}
