package acp

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestA8DSHLabel(t *testing.T) {
	const id = "7b6bc045-487f-4292-82f1-303bddf22906"
	home, work := t.TempDir(), t.TempDir()
	t.Setenv("DSH_HOME", t.TempDir())
	a := &Agent{dsh: true, workDir: work, staticEnv: map[string]string{"DSH_HOME": home}}
	dir := filepath.Join(home, "storages", "session_projcache", "sessions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	good := fmt.Sprintf(`{"version":7,"record":{"identity":{"formatVersion":4,"cwd":%q,"createdAt":9,"isSeeded":false,"inheritedEventCount":0},"rows":{"title":{"ver":1,"seq":9,"val":"项目\n标题"},"message":{"val":"private"}}}}`, work)
	write := func(key, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, key+".json"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range []string{id, "session-" + id} {
		write(key, good)
		if got := a.A8DSHLabel(key); got != "项目 标题" {
			t.Fatalf("got %q", got)
		}
	}
	for _, bad := range []string{"../" + id, strings.ToUpper(id), "session-session-" + id, id + "/../../", id + ":evil", "fake"} {
		if got := a.A8DSHLabel(bad); got != "" {
			t.Fatalf("untrusted id %q accepted", bad)
		}
	}
	for _, body := range []string{
		strings.Replace(good, `"version":7`, `"version":6`, 1),
		strings.Replace(good, `"formatVersion":4`, `"formatVersion":5`, 1),
		strings.Replace(good, `"ver":1`, `"ver":2`, 1),
		strings.Replace(good, `"title"`, `"other"`, 1),
		strings.Replace(good, fmt.Sprintf("%q", work), fmt.Sprintf("%q", t.TempDir()), 1),
		good + strings.Repeat(" ", 1<<20),
		"{}",
	} {
		write(id, body)
		if got := a.A8DSHLabel(id); got != "" {
			t.Fatalf("unexpected label %q", got)
		}
	}
	link := filepath.Join(dir, id+".json")
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("session-"+id+".json", link); err == nil && a.A8DSHLabel(id) != "" {
		t.Fatal("followed redirected label")
	}
}
