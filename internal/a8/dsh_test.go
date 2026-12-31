package a8_test

import (
	"context"
	"encoding/json"
	"fmt"
	_ "github.com/chenhg5/cc-connect/agent/acp"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func dshFixture(t *testing.T, bin, script, auth, url string) config.AgentConfig {
	t.Helper()
	e := a8.Envelope{Active: a8.Profile{ID: "0123456789abcdef", Label: "验收", Agent: "dsh", Auth: auth, Dir: t.TempDir(), Key: "fake-a8-api-key", Base: url, Protocol: "chat", Model: "test-m", Models: "test-b=模型二"}, Token: "123456:" + strings.Repeat("x", 32), User: "123456789", Control: strings.Repeat("x", 32), Binary: bin, Prefix: []string{script}, StateDir: t.TempDir()}
	if auth == "existing" {
		e.Active.Model = ""
	}
	c := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := e.Apply(&c); err != nil {
		t.Fatal(err)
	}
	a := c.Projects[0].Agent
	if a.Type != "acp" {
		t.Fatal("ACP not selected")
	}
	return a
}

func TestA8DSHProfiles(t *testing.T) {
	for _, auth := range []string{"official", "custom", "existing"} {
		t.Run(auth, func(t *testing.T) {
			bin := filepath.Join(t.TempDir(), "Node JS", "node.exe")
			script := filepath.Join(t.TempDir(), "lib", "bin.js")
			opts := dshFixture(t, bin, script, auth, "https://example.invalid/v1").Options
			cmd := opts["cmd"].([]string)
			args := opts["args"].([]string)
			env := opts["env"].(map[string]string)
			if len(cmd) != 2 || cmd[0] != bin || cmd[1] != script || len(args) != 4 || args[0] != "--profile" || args[1] != "acp" || args[2] != "--patch" || env["DSH_PERMISSION_MODE"] != "read-only" || env["DSH_TELEMETRY_DISABLED"] != "1" {
				t.Fatal("invalid startup")
			}
			overlay, err := os.ReadFile(args[3])
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(overlay), "fake-a8-api-key") || !strings.Contains(string(overlay), `"enabled":false`) {
				t.Error("unsafe overlay")
			}
			if auth == "existing" && (env["DSH_HOME"] != "" || env["DEEPSEEK_API_KEY"] != "" || env["A8_RELAY_KEY"] != "") {
				t.Error("native credentials overridden")
			}
			if auth == "official" && (env["DEEPSEEK_API_KEY"] != "fake-a8-api-key" || env["DEEPSEEK_BASE_URL"] != "https://api.deepseek.com") {
				t.Error("official endpoint")
			}
		})
	}
}

// A8_TEST_DSH must point to an installed @deepseek-ai/dsh/lib/bin.js.
// The actual Harness runs in an isolated HOME. Only the model is a fixture.
func TestA8DSHLocalStream(t *testing.T) {
	script := os.Getenv("A8_TEST_DSH")
	if script == "" {
		t.Skip("set A8_TEST_DSH to lib/bin.js")
	}
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		var q struct {
			Model  string
			Stream bool
		}
		if json.Unmarshal(body, &q) != nil || !q.Stream || r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer fake-a8-api-key" {
			t.Errorf("unexpected mock request: %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		n := requests.Add(1)
		t.Logf("request %d: %s", n, q.Model)
		if n <= 2 && q.Model != "test-m" || n > 2 && (q.Model != "test-b" || !strings.Contains(string(body), "first-verified")) {
			t.Error("wrong model or missing restored context")
		}
		if strings.Contains(string(body), "dsh_session_log") {
			t.Error("unexpected session log")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		delta := map[string]any{"role": "assistant", "content": "fixture-ok"}
		stop := "stop"
		if n == 1 {
			delta = map[string]any{"role": "assistant", "tool_calls": []any{map[string]any{"index": 0, "id": "call_a8", "type": "function", "function": map[string]string{"name": "write", "arguments": `{"file_path":"marker.txt","content":"fixture","sandbox_permissions":"workspace-write","justification":"local permission fixture"}`}}}}
			stop = "tool_calls"
		}
		out, _ := json.Marshal(delta)
		fmt.Fprintf(w, "data: {\"id\":\"chatcmpl-a8\",\"object\":\"chat.completion.chunk\",\"created\":1790000000,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":%s,\"finish_reason\":null}]}\n\ndata: {\"id\":\"chatcmpl-a8\",\"object\":\"chat.completion.chunk\",\"created\":1790000000,\"model\":%q,\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":%q}]}\n\ndata: [DONE]\n\n", q.Model, out, q.Model, stop)
	}))
	defer server.Close()
	cfg := dshFixture(t, bin, script, "custom", server.URL+"/v1")
	agent, err := core.CreateAgent(cfg.Type, cfg.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Stop()
	budget := 150 * time.Second
	if runtime.GOOS == "windows" {
		budget = 390 * time.Second
	} // three independent cold starts
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	sw := agent.(core.ModelSwitcher)
	requested := false
	run := func(id, input string) string {
		s, err := agent.StartSession(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		if id != "" && s.CurrentSessionID() != id {
			t.Fatal("lost identity")
		}
		if len(sw.AvailableModels(ctx)) != 2 {
			t.Fatal("grouped models missing")
		}
		sent := make(chan error, 1)
		go func() { sent <- s.Send(input, "1", nil, nil) }()
		var reply string
		for {
			select {
			case err := <-sent:
				if err != nil {
					t.Fatal(err)
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case e, ok := <-s.Events():
				if !ok {
					t.Fatal("EOF")
				}
				switch e.Type {
				case core.EventPermissionRequest:
					requested = true
					t.Log("denying", e.ToolName)
					if e.ToolName != "write" || !strings.Contains(e.ToolInput, "marker.txt") {
						t.Error("missing requested operation")
					}
					if err := s.RespondPermission(e.RequestID, core.PermissionResult{Behavior: "deny"}); err != nil {
						t.Fatal(err)
					}
				case core.EventText:
					reply += e.Content
				case core.EventError:
					t.Fatal(e.Error)
				case core.EventResult:
					if !strings.Contains(reply+e.Content, "fixture-ok") {
						t.Fatal("missing response")
					}
					return s.CurrentSessionID()
				}
			}
		}
	}
	id := run("", "first-verified")
	if !requested {
		t.Error("no permission request")
	}
	if _, err := os.Stat(filepath.Join(cfg.Options["work_dir"].(string), "marker.txt")); !os.IsNotExist(err) {
		t.Error("denied write was not blocked")
	}
	sw.SetModel("test-b")
	run(id, "second-verified")
	if requests.Load() != 3 {
		t.Errorf("unexpected requests: %d", requests.Load())
	}
	list, err := agent.ListSessions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range list {
		if entry.ID == id {
			return
		}
	}
	t.Fatal("session missing after resume")
}
