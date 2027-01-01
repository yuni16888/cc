package acp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// Force the official ACP server to advertise one item per page. No model
// request or access to a user's normal DSH_HOME is necessary.
func TestA8DSHNativeListPagination(t *testing.T) {
	script := os.Getenv("A8_TEST_DSH")
	if script == "" {
		t.Skip("requires installed @deepseek-ai/dsh/lib/bin.js")
	}
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	home, cwd, other := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	patch := filepath.Join(home, "test.patch.yml")
	body := `[{"id":"acp","config":{"sessionListPageSize":1}},{"id":"session-log-deepseek","config":{"enabled":false}}]`
	if err := os.WriteFile(patch, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	a := &Agent{cmd: bin, args: []string{script, "--profile", "acp", "--patch", patch}, dsh: true, workDir: cwd, staticEnv: map[string]string{"DSH_HOME": home},
		extraEnv: []string{"DSH_HOME=" + home, "DSH_TELEMETRY_DISABLED=1", "DSH_PERMISSION_MODE=read-only", "DEEPSEEK_API_KEY=fake-local-list", "DEEPSEEK_BASE_URL=http://127.0.0.1:1"}}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	tr, _, stop, err := a.probeSpawn(ctx, cwd)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if _, err := probeInitialize(ctx, tr); err != nil {
		t.Fatal(err)
	}
	create := func(dir string) string {
		raw, err := tr.call(ctx, "session/new", map[string]any{"cwd": dir, "mcpServers": []any{}})
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ SessionID string }
		if json.Unmarshal(raw, &result) != nil || !validDSHSessionID(result.SessionID) {
			t.Fatal("missing native session id")
		}
		if _, err := tr.call(ctx, "session/close", map[string]any{"sessionId": result.SessionID}); err != nil {
			t.Fatal(err)
		}
		return result.SessionID
	}
	older := create(cwd)
	create(other)
	newer := create(cwd)
	start, err := probeSessionPage(ctx, tr, cwd, "")
	if err != nil || start == nil || len(start.Sessions) != 1 || start.NextCursor == "" {
		t.Fatalf("missing native cursor: %v", err)
	}
	stop()
	sessions, err := a.ListSessions(ctx)
	if err != nil || len(sessions) != 2 || sessions[0].ID != newer || sessions[1].ID != older {
		t.Fatalf("wrong scope/order: count=%d err=%v", len(sessions), err)
	}
	// The official server presents creation order. A resumed older thread
	// can be the one written most recently. Only touch our isolated fixture.
	root, work := a.dshOpenHome(newer)
	if root == nil {
		t.Fatal("cannot find native DSH home")
	}
	defer func() { _ = root.Close() }()
	f, _, err := dshOpenLog(root, work, newer)
	if err != nil {
		t.Fatal(err)
	}
	file := f.Name()
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	earlier := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, earlier, earlier); err != nil {
		t.Fatal(err)
	}
	recent, err := a.A8RecentSessions(ctx)
	if err != nil || len(recent) != 2 || recent[0].ID != older || recent[1].ID != newer || !recent[0].ModifiedAt.After(recent[1].ModifiedAt) {
		t.Fatalf("wrong activity order: count=%d err=%v", len(recent), err)
	}
}
