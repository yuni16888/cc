package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestA8CodexSnapshot(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	u, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	id := u.String()
	dir := filepath.Join(home, "sessions", time.Unix(u.Time().UnixTime()).Local().Format("2006/01/02"))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-2026-01-01T01-02-03-"+id+".jsonl")
	a := &Agent{readOnlyCatalog: true, workDir: work, codexHome: home}
	fixture := func(thread, cwd string, src any, rows string) string {
		t.Helper()
		meta, _ := json.Marshal(map[string]any{"type": "session_meta", "payload": map[string]any{"id": thread, "cwd": cwd, "source": src}})
		text := string(meta) + "\n" + rows
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return text
	}
	const public = `{"type":"event_msg","payload":{"type":"task_started"}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"old"}]}}
{"timestamp":"2026-01-01T00:00:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"one"}]}}
{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"commentary","content":[{"type":"output_text","text":"two"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"three"}]}}
{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"final_answer","content":[{"type":"output_text","text":"four"}]}}
{"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<environment_context>secret"}]}}
{"type":"response_item","payload":{"type":"message","role":"developer","content":[{"type":"input_text","text":"secret"}]}}
{"type":"response_item","payload":{"type":"reasoning","role":"assistant","content":[{"type":"output_text","text":"secret"}]}}
{"type":"response_item","payload":{"type":"function_call_output","role":"assistant","content":[{"type":"output_text","text":"secret"}]}}
{"type":"response_item","payload":{"type":"message","role":"assistant","phase":"analysis","content":[{"type":"output_text","text":"secret"}]}}
{"type":"event_msg","payload":{"type":"agent_reasoning","message":"secret"}}
`
	for _, status := range []string{"task_started", "task_complete", "turn_aborted"} {
		rows := fmt.Sprintf(`{"type":"response_item","payload":{"type":"function_call_output","output":"%s"}}
%s{"type":"event_msg","payload":{"type":%q,"last_agent_message":"secret"}}
{"type":"event_m`, strings.Repeat("x", int(codexRolloutTailBytes)+10), public, status)
		orig := fixture(id, work, "vscode", rows)
		entries, state, err := a.A8CodexSnapshot(context.Background(), id)
		if err != nil || state != status || len(entries) != 4 || entries[0].Timestamp.IsZero() {
			t.Fatalf("got %d entries, status %q: %v", len(entries), state, err)
		}
		for i, want := range []string{"one", "two", "three", "four"} {
			if entries[i].Content != want || entries[i].Role != []string{"user", "assistant"}[i%2] {
				t.Fatalf("unexpected content at %d", i)
			}
		}
		if b, err := os.ReadFile(path); err != nil || string(b) != orig {
			t.Fatal("snapshot changed transcript")
		}
	}
	deny := func() {
		t.Helper()
		if entries, state, err := a.A8CodexSnapshot(context.Background(), id); err == nil || len(entries) > 0 || state != "" {
			t.Fatal("untrusted transcript accepted")
		}
	}
	a.readOnlyCatalog = false
	deny()
	a.readOnlyCatalog = true
	fixture(id+"-other", work, "cli", public)
	deny()
	fixture(id, t.TempDir(), "cli", public)
	deny()
	fixture(id, "", "cli", public)
	deny()
	fixture(id, work, map[string]any{"subagent": map[string]any{"thread_spawn": "test"}}, public)
	deny()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := a.A8CodexSnapshot(ctx, id); !errors.Is(err, context.Canceled) {
		t.Fatal("ignored cancellation")
	}
}
