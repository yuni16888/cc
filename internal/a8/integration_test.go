package a8_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/chenhg5/cc-connect/agent/codex"
	_ "github.com/chenhg5/cc-connect/agent/opencode"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
)

// Real CLI and native on-disk thread store, simulated provider only.
// Run explicitly because this test requires a separately installed Codex.
func TestA8CodexLocalStream(t *testing.T) {
	if os.Getenv("A8_TEST_CLI") != "1" {
		t.Skip("requires A8_TEST_CLI=1 and Codex CLI")
	}
	for _, mode := range []string{"custom", "existing"} {
		t.Run(mode, func(t *testing.T) { checkCodexFlow(t, mode) })
	}
}

func checkCodexFlow(t *testing.T, mode string) {
	bin, err := exec.LookPath("codex")
	if err != nil {
		t.Fatal(err)
	}
	home, dir := t.TempDir(), t.TempDir()
	for _, v := range []string{"OPENAI_API_KEY", "CODEX_API_KEY", "OPENAI_BASE_URL", "CODEX_API_BASE", "CODEX_ACCESS_TOKEN"} {
		t.Setenv(v, "")
	}
	t.Setenv("CODEX_HOME", home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	var mu sync.Mutex
	running, interrupted := make(chan struct{}), make(chan struct{})
	var calls []string
	if err := os.WriteFile(filepath.Join(dir, "fixture.txt"), []byte("fixture-proof-a8"), 0600); err != nil {
		t.Fatal(err)
	}
	var prior, toolResult, toolSeen bool
	const fakeKey = "a8-local-test-only"
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.Method != "POST" || r.URL.Path != "/v1/responses" || r.Header.Get("Authorization") != "Bearer "+fakeKey {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(401)
			return
		}
		b, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		var q struct {
			Model  string
			Stream bool
			Input  json.RawMessage
			Tools  []struct{ Name string }
		}
		if err := json.Unmarshal(b, &q); err != nil || !q.Stream {
			t.Errorf("request format: %v", err)
			w.WriteHeader(400)
			return
		}
		calls = append(calls, q.Model)
		t.Logf("stream request %d · model %s", len(calls), q.Model)
		w.Header().Set("Content-Type", "text/event-stream")
		id := fmt.Sprintf("resp_%d", len(calls))
		type obj = map[string]any
		send := func(event string, data obj) {
			data["type"] = event
			body, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body)
			w.(http.Flusher).Flush()
		}
		send("response.created", obj{"response": obj{"id": id, "status": "in_progress", "output": []obj{}}})
		if len(calls) == 4 {
			close(running)
			select {
			case <-r.Context().Done():
				close(interrupted)
			case <-time.After(10 * time.Second):
				t.Error("provider stream still open")
			}
			return
		}
		var item obj
		if len(calls) == 1 {
			var available bool
			for _, tool := range q.Tools {

				if tool.Name == "exec_command" {
					available = true
				}
			}
			if !available {
				t.Error("missing exec_command")
			}
			item = obj{"type": "function_call", "name": "exec_command", "id": "fc_a8", "call_id": "call_a8", "arguments": `{"cmd":"cat fixture.txt","login":false}`}
		} else {
			text := "bridge-test-one"
			if q.Model == "gpt-5.3-codex" {
				prior = strings.Contains(string(q.Input), "bridge-test-one") && strings.Contains(string(q.Input), "prompt-one")
				text = "bridge-test-two"
			} else {
				var testInput []struct{ Type, Output string }
				json.Unmarshal(q.Input, &testInput)
				for _, v := range testInput {
					if v.Type == "function_call_output" {
						toolResult = strings.Contains(v.Output, "fixture-proof-a8")
					}
				}

			}
			item = obj{"type": "message", "id": "msg_" + id, "role": "assistant", "content": []obj{{"type": "output_text", "text": text, "annotations": []any{}}}}
			send("response.output_item.added", obj{"output_index": 0, "item": obj{"type": "message", "id": "msg_" + id, "role": "assistant", "content": []any{}}})
			send("response.output_text.delta", obj{"output_index": 0, "content_index": 0, "delta": text, "item_id": "msg_" + id})
		}
		send("response.output_item.done", obj{"output_index": 0, "item": item})
		send("response.completed", obj{"response": obj{"id": id, "status": "completed", "output": []obj{item}, "usage": obj{"input_tokens": 100, "output_tokens": 10, "total_tokens": 110}}})
	}))
	defer relay.Close()
	env := a8.Envelope{Active: a8.Profile{ID: "0123456789abcdef", Label: "验收", Agent: "codex", Dir: dir, Key: fakeKey, Base: relay.URL + "/v1", Protocol: "responses", Model: "gpt-5.4", Models: "gpt-5.3-codex"}, Token: "123456:" + strings.Repeat("x", 32), User: "123456789", Control: strings.Repeat("x", 32), Binary: bin}
	env.Active.Auth = mode
	data := map[string]string{"auth.json": `{"OPENAI_API_KEY":"fixture-preserve-only"}`, "config.toml": "# preserve existing file\n"}
	if mode == "existing" {
		t.Setenv("A8_TEST_LOCAL_PROVIDER", fakeKey)
		data["config.toml"] += fmt.Sprintf(`model_provider = "fixture"
[model_providers.fixture]
name = "Local fixture"
base_url = %q
env_key = "A8_TEST_LOCAL_PROVIDER"
wire_api = "responses"
`, relay.URL+"/v1")
	}
	for file, want := range data {
		path := filepath.Join(home, file)
		if err := os.WriteFile(path, []byte(want), 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if got, err := os.ReadFile(path); err != nil || string(got) != want {
				t.Errorf("native %s changed", file)
			}
		})
	}
	cfg := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := env.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	profile := cfg.Projects[0].Agent
	a, err := core.CreateAgent(profile.Type, profile.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	if mode == "custom" {
		p := a.(core.ProviderSwitcher)
		p.SetProviders([]core.ProviderConfig{{Name: profile.Providers[0].Name}})
		if !p.SetActiveProvider("a8") {
			t.Fatal("provider")
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 55*time.Second)
	defer cancel()
	run := func(thread, prompt, want string) string {
		t.Helper()
		s, err := a.StartSession(ctx, thread)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		s.(interface{ SetA8Progress(bool) }).SetA8Progress(true)
		id := s.CurrentSessionID()
		if id == "" || thread != "" && id != thread {
			t.Fatal("native thread id mismatch")
		}
		if err := s.Send(prompt, "1", nil, nil); err != nil {
			t.Fatal(err)
		}
		var reply string
		for {
			select {
			case ev, ok := <-s.Events():
				if !ok {
					t.Fatal("unexpected EOF")
				}
				t.Logf("event %s", ev.Type)
				switch ev.Type {
				case core.EventToolUse:
					toolSeen = true
				case core.EventText:
					reply += ev.Content
				case core.EventError:
					t.Fatal(ev.Error)
				case core.EventResult:
					if !strings.Contains(reply+ev.Content, want) {
						t.Fatalf("missing %q", want)
					}
					return id
				}
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			}
		}
	}
	id := run("", "prompt-one", "bridge-test-one")
	if !toolSeen {
		t.Error("no tool event")
	}
	list, err := a.ListSessions(ctx)
	var found bool
	for _, s := range list {
		if s.ID == id {
			found = true
		}
	}
	if !found {
		t.Errorf("native thread not listed: %v", err)
	}
	a.(core.ModelSwitcher).SetModel("gpt-5.3-codex")
	run(id, "prompt-two", "bridge-test-two")
	hist, err := a.(core.HistoryProvider).GetSessionHistory(ctx, id, 0)
	if err != nil || len(hist) < 4 {
		t.Fatalf("native transcript has %d entries, err=%v", len(hist), err)
	}
	s, err := a.StartSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Send("hold", "2", nil, nil); err != nil {
		t.Fatal(err)
	}
	select {
	case <-running:
	case <-time.After(10 * time.Second):
		t.Fatal("no active request")
	}
	if accepted, err := s.(core.UserInputSteerer).SteerUserInput("additional requirement"); err != nil || !accepted {
		t.Errorf("steering accepted=%v err=%v", accepted, err)
	}
	// This adapter stops by closing its dedicated app-server process.
	if err := s.Close(); err != nil || s.Alive() {
		t.Fatalf("alive after close=%v error=%v", s.Alive(), err)
	}
	select {
	case <-interrupted:
	case <-time.After(5 * time.Second):
		t.Fatal("provider stream not interrupted")
	}

	mu.Lock()
	defer mu.Unlock()
	if strings.Join(calls, ",") != "gpt-5.4,gpt-5.4,gpt-5.3-codex,gpt-5.3-codex" || !prior || !toolResult {
		t.Fatalf("models=%v priorContext=%v toolResult=%v", calls, prior, toolResult)
	}
}

// The actual OpenCode command writes its own database under a temporary HOME.
// Only incoming loopback requests with the dummy API key are accepted.
func TestA8OpenCodeLocalStream(t *testing.T) {
	if os.Getenv("A8_TEST_OPENCODE") != "1" {
		t.Skip("requires A8_TEST_OPENCODE=1 and OpenCode CLI")
	}
	for _, protocol := range []string{"chat", "messages"} {
		t.Run(protocol, func(t *testing.T) { runOpenCode(t, protocol) })
	}
}
func runOpenCode(t *testing.T, protocol string) {
	bin, err := exec.LookPath("opencode")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	for _, v := range []string{"HOME", "USERPROFILE", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(v, home)
	}
	for _, v := range []string{"OPENAI_API_KEY", "ANTHROPIC_API_KEY", "OPENCODE_API_KEY", "OPENCODE_CONFIG", "OPENCODE_CONFIG_CONTENT", "OPENCODE_AUTH_CONTENT"} {
		t.Setenv(v, "")
	}
	t.Setenv("OPENCODE_DISABLE_AUTOUPDATE", "1")
	t.Setenv("OPENCODE_DISABLE_MODELS_FETCH", "1")
	t.Setenv("OPENCODE_DISABLE_DEFAULT_PLUGINS", "1")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	const key = "a8-opencode-local-test-only"
	relay := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.URL.Path == "/v1/chat/completions" && r.Header.Get("Authorization") == "Bearer "+key
		if protocol == "messages" {
			auth = r.URL.Path == "/v1/messages" && r.Header.Get("x-api-key") == key
		}
		if r.Method != "POST" || !auth {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(401)
			return
		}
		var q struct {
			Model  string
			Stream bool
		}
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.Model != "a8demo" || !q.Stream {
			t.Errorf("request incompatible model=%q stream=%v", q.Model, q.Stream)
			w.WriteHeader(400)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		if protocol == "messages" {
			fmt.Fprint(w, `event: message_start
data: {"type":"message_start","message":{"id":"msg_a8","type":"message","role":"assistant","content":[],"model":"a8demo","stop_reason":null,"stop_sequence":null,"usage":{"input_tokens":1,"output_tokens":0}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"a8-chat-ok"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"end_turn","stop_sequence":null},"usage":{"output_tokens":4}}

event: message_stop
data: {"type":"message_stop"}

`)
			return
		}
		fmt.Fprint(w, `data: {"id":"chatcmpl-a8","object":"chat.completion.chunk","created":1700000000,"model":"a8demo","choices":[{"index":0,"delta":{"role":"assistant","content":"a8-chat-ok"},"finish_reason":null}]}

data: {"id":"chatcmpl-a8","object":"chat.completion.chunk","created":1700000000,"model":"a8demo","choices":[{"index":0,"delta":{},"finish_reason":"stop"}]}

data: [DONE]

`)
	}))
	defer relay.Close()
	env := a8.Envelope{OpenCodeStandalone: os.Getenv("A8_TEST_OPENCODE_V2") == "1", Active: a8.Profile{ID: "0123456789abcdef", Label: "验收", Agent: "opencode", Dir: t.TempDir(), Key: key, Base: relay.URL + "/v1", Protocol: protocol, Model: "a8demo"}, Token: "123456:" + strings.Repeat("x", 32), User: "123456789", Control: strings.Repeat("x", 32), Binary: bin}
	cfg := config.Config{Projects: []config.ProjectConfig{{}}}
	if err := env.Apply(&cfg); err != nil {
		t.Fatal(err)
	}
	profile := cfg.Projects[0].Agent
	a, err := core.CreateAgent(profile.Type, profile.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	s, err := a.StartSession(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err := s.Send("demo", "1", nil, nil); err != nil {
		t.Fatal(err)
	}
	reply := ""
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok {
				t.Fatal("unexpected EOF")
			}
			switch ev.Type {
			case core.EventText:
				reply += ev.Content
			case core.EventError:
				t.Fatal(ev.Error)
			case core.EventResult:
				if !strings.Contains(reply+ev.Content, "a8-chat-ok") || s.CurrentSessionID() == "" {
					t.Fatal("missing reply or session ID")
				}
				return
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
