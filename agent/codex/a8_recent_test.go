package codex

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestA8RecentSessionsCodex(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	a := &Agent{readOnlyCatalog: true, codexHome: home, workDir: work, ignoreSessionPrefixes: []string{"internal:"}}
	ctx := context.Background()
	if got, err := a.A8RecentSessions(ctx); err != nil || len(got) != 0 {
		t.Fatalf("empty home: %v, %v", got, err)
	}
	base := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	segment := func(id, part, prompt string, offset time.Duration) string {
		t.Helper()
		path := writeFilterRolloutPart(t, home, work, id, part, prompt)
		if err := os.Chtimes(path, base, base.Add(offset)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	segment("first", "old", "原话", 0)
	segment("second", "other", "其他", time.Hour)
	segment("first", "latest", "继续", 2*time.Hour)
	writeFilterRollout(t, home, t.TempDir(), "another-project", "other")
	writeFilterRollout(t, home, work, "empty")
	writeFilterRollout(t, home, work, "internal", "internal: hidden")
	archived := filepath.Join(home, "archived_sessions")
	if err := os.Mkdir(archived, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(segment("archived", "late", "old", 4*time.Hour), filepath.Join(archived, "archived.jsonl")); err != nil {
		t.Fatal(err)
	}
	replaceSource := func(id, source string) (string, string) {
		t.Helper()
		path := segment(id, "p", "prompt", 3*time.Hour)
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		body := strings.Replace(string(data), `"source":"cli"`, `"source":`+source, 1)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, base, base); err != nil {
			t.Fatal(err)
		}
		return path, body
	}
	replaceSource("child", `{"subagent":{"thread_spawn":{"parent_thread_id":"first"}}}`)
	path, body := replaceSource("exec", `"exec"`)
	rows, err := a.A8RecentSessions(ctx)
	if err != nil || len(rows) != 3 || rows[0].ID != "first" || rows[0].Summary != "原话" ||
		!rows[0].ModifiedAt.Equal(base.Add(2*time.Hour)) || rows[1].ID != "second" || rows[2].ID != "exec" {
		t.Fatalf("unexpected recent list: %+v, %v", rows, err)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != body {
		t.Fatalf("catalog altered rollout: %v", err)
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := a.A8RecentSessions(cancelled); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation: %v", err)
	}
	a.readOnlyCatalog = false
	if got, err := a.A8RecentSessions(ctx); err == nil || len(got) != 0 {
		t.Fatalf("non-A8 activation: %+v, %v", got, err)
	}
}

func TestA8RecentSessionsCodexRefusesLinks(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	a := &Agent{readOnlyCatalog: true, codexHome: home, workDir: work}
	target := writeFilterRolloutPart(t, t.TempDir(), work, "external", "link", "private")
	writeFilterRollout(t, home, work, "ok", "local")
	link := filepath.Join(home, "sessions", "rollout-link-external.jsonl")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	// Wine can report a successful CreateSymbolicLink without creating a file.
	if info, err := os.Lstat(link); os.IsNotExist(err) {
		t.Skip("no symlink created by this filesystem")
	} else if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("invalid link fixture: %v", err)
	}
	if got, err := a.A8RecentSessions(context.Background()); err == nil || len(got) != 0 {
		t.Fatalf("unexpected activation with unsafe catalog: %+v, %v", got, err)
	}
}
