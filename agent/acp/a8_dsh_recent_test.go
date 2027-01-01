package acp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
	"github.com/klauspost/compress/zstd"
)

func TestA8DSHRecent(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	a := &Agent{dsh: true, workDir: work, staticEnv: map[string]string{"DSH_HOME": home}}
	if items, err := a.dshOrderRecent(t.Context(), nil); err != nil || len(items) != 0 {
		t.Fatalf("empty list: %v, %v", items, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := a.A8RecentSessions(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("did not stop before ACP probe")
	}
	first := time.Now().Truncate(time.Second).Add(-time.Hour)
	header := func(id, dir string) []byte {
		return fmt.Appendf(nil, `{"type":"session","version":4,"id":%q,"cwd":%q,"isSeeded":false,"createdAt":1,"delegationDepth":0}`+"\n", id, dir)
	}
	write := func(id string, data []byte, ts time.Time, compressed bool) {
		t.Helper()
		dir := filepath.Join(home, "sessions", dshSegment(work, true), dshSegment(id, false))
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		name := filepath.Join(dir, "session.v4.jsonl")
		if compressed {
			name += ".zstd"
		}
		if err := os.WriteFile(name, data, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(name, ts, ts); err != nil {
			t.Fatal(err)
		}
	}
	write("new", header("new", work), first, false)
	write("old", header("old", work), first.Add(-time.Minute), false)
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = enc.Close() }()
	write("old", enc.EncodeAll(header("old", work), nil), first.Add(time.Minute), true)
	list := func() []core.AgentSessionInfo { return []core.AgentSessionInfo{{ID: "new"}, {ID: "old"}} }
	got, err := a.dshOrderRecent(t.Context(), list())
	if err != nil || len(got) != 2 || got[0].ID != "old" || !got[0].ModifiedAt.Equal(first.Add(time.Minute)) || !got[1].ModifiedAt.Equal(first) {
		t.Fatalf("wrong activity order %v, %v", got, err)
	}
	reject := func(items []core.AgentSessionInfo) {
		t.Helper()
		if got, err := a.dshOrderRecent(t.Context(), items); !errors.Is(err, errDSHRecent) || got != nil {
			t.Fatal("returned ambiguous list", got, err)
		}
	}
	reject(make([]core.AgentSessionInfo, 4097))
	reject([]core.AgentSessionInfo{{ID: "new"}, {ID: "../old"}})
	reject([]core.AgentSessionInfo{{ID: "new"}, {ID: "missing"}})
	write("new", header("new", t.TempDir()), first, false)
	reject(list())
	write("new", header("wrong", work), first, false)
	reject(list())
	write("new", header("new", work), time.Now().Add(time.Hour), false)
	reject(list())
	write("new", header("new", work), first, false)
	write("old", []byte("broken"), first.Add(time.Minute), true)
	reject(list())
}
