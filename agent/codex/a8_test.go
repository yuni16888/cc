package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestA8ReadOnlyCatalog(t *testing.T) {
	work, home := t.TempDir(), t.TempDir()
	cwd, _ := json.Marshal(work)
	body := `{"type":"session_meta","payload":{"id":"a8demo","cwd":` + string(cwd) + `,"source":"exec","originator":"codex_exec"}}
{"type":"response_item","payload":{"role":"user","content":[{"type":"input_text","text":"hello"}]}}
`
	dir := filepath.Join(home, "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "rollout-a8demo.jsonl")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	for _, a8 := range []bool{true, false} {
		a := &Agent{readOnlyCatalog: a8, workDir: work, codexHome: home}
		sessions, err := a.ListSessions(context.Background())
		if err != nil || len(sessions) != 1 || sessions[0].ID != "a8demo" {
			t.Fatalf("bad list %v, %v", sessions, err)
		}
		text, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if a8 && string(text) != body {
			t.Error("A8 list changed native file")
		}
		if !a8 && !strings.Contains(string(text), `"source":"cli"`) {
			t.Error("original migration disabled")
		}
	}
}
