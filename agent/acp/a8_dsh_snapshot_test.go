package acp

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"
)

func TestA8DSHSnapshotSegments(t *testing.T) {
	for _, tc := range []struct {
		raw     string
		project bool
		want    string
	}{
		{`C:\测试\😀 ~\`, true, "--C-~6D4B~8BD5-~D83D~DE00~0020~007E---"},
		{"/tmp/TestLocalDSPayload289657128/001", true, "--tmp-TestLocalDSPayload289657128-001--"},
		{"/", true, "--root--"},
		{"/" + strings.Repeat("a", 300), true, "--" + strings.Repeat("a", 251) + "--"},
		{"a../~测", false, "a..~002F~007E~6D4B"},
		{"..", false, "~002E~002E"},
	} {
		if got := dshSegment(tc.raw, tc.project); got != tc.want {
			t.Errorf("key %q, want %q", got, tc.want)
		}
	}
}

func TestA8DSHSnapshot(t *testing.T) {
	home, work := t.TempDir(), t.TempDir()
	t.Setenv("DSH_HOME", t.TempDir())
	const id = "A-测试"
	dir := filepath.Join(home, "sessions", dshSegment(work, true), dshSegment(id, false))
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	header := fmt.Sprintf(`{"type":"session","version":4,"id":"A-测试","cwd":%q,"isSeeded":false,"createdAt":1,"delegationDepth":0}`+"\n", work)
	rows := `{"type":"turn/start","seq":0,"time":1,"data":{}}
{"type":"user/message","seq":1,"time":2,"surfaceOp":"append","data":{"role":"user","source":{"kind":"user"},"content":[{"type":"text","text":"hello"},{"type":"file","text":"secret"}]}}
{"type":"user/message","seq":2,"time":3,"surfaceOp":"append","data":{"role":"user","source":{"kind":"system"},"content":[{"type":"text","text":"injected"}]}}
{"type":"assistant/message","seq":3,"time":4,"surfaceOp":"append","data":{"message":{"role":"assistant","source":{"kind":"model"},"content":[{"type":"thinking","text":"thought"},{"type":"text","text":"world"},{"type":"tool-call","text":"tool"}]}}}
{"type":"tool/result","seq":4,"time":5,"surfaceOp":"append","data":{"text":"tool result"}}
{"type":"user/message","seq":5,"time":6,"sourceEventSeqs":[4],"surfaceOp":{"op":"replace","startSeq":4,"endSeq":4},"data":{"role":"user","source":{"kind":"system"},"content":[{"type":"text","text":"summary"}]}}
{"type":"turn/end","seq":6,"time":7,"data":{"reason":{"kind":"completed"}}}
`
	path := filepath.Join(dir, "session.v4.jsonl")
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a := &Agent{dsh: true, workDir: work, staticEnv: map[string]string{"DSH_HOME": home}}
	reject := func() {
		t.Helper()
		if got, _, err := a.A8DSHSnapshot(t.Context(), id); err == nil || len(got) != 0 {
			t.Errorf("accepted invalid transcript: %v", got)
		}
	}
	for _, bad := range []string{
		strings.Replace(header, "A-测试", "wrong", 1),
		strings.Replace(header, `"version":4`, `"version":5`, 1),
		strings.Replace(header, `"isSeeded"`, `"origin":"subagent","isSeeded"`, 1),
		strings.Replace(header, `"delegationDepth":0`, `"delegationDepth":1`, 1),
		strings.Replace(header, fmt.Sprintf("%q", work), fmt.Sprintf("%q", t.TempDir()), 1),
	} {
		write(path, []byte(bad+rows))
		reject()
	}
	write(path, []byte(header+rows))
	a.dsh = false
	reject()
	a.dsh = true
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := a.A8DSHSnapshot(ctx, id); err != context.Canceled {
		t.Fatal(err)
	}
	check := func(phase string) {
		t.Helper()
		items, state, err := a.A8DSHSnapshot(t.Context(), id)
		if err != nil || state != phase || len(items) != 2 || items[0].Role != "user" || items[0].Content != "hello" || items[1].Role != "assistant" || items[1].Content != "world" {
			t.Fatalf("snapshot=%v state=%q err=%v", items, state, err)
		}
	}
	check("task_complete")
	enc, err := zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = enc.Close() }()
	data := enc.EncodeAll([]byte(header), nil)
	data = enc.EncodeAll([]byte(strings.Replace(rows, "completed", "aborted", 1)), data)
	write(path+".zstd", data)
	check("turn_aborted")
	// A malformed newer artifact must not cause fallback to stale plaintext.
	write(path+".zstd", data[:len(data)-3])
	reject()
	if err := os.Remove(path + ".zstd"); err != nil {
		t.Fatal(err)
	}
	// A non-regular candidate must not silently fall through to plaintext.
	if err := os.Mkdir(path+".zstd", 0700); err != nil {
		t.Fatal(err)
	}
	reject()
	if err := os.Remove(path + ".zstd"); err != nil {
		t.Fatal(err)
	}
	t.Run("symlink", func(t *testing.T) {
		link := path + ".zstd"
		if err := os.Symlink(path, link); err != nil {
			t.Skipf("cannot create symbolic link: %v", err)
		}
		// Wine can report CreateSymbolicLink success without creating it.
		info, err := os.Lstat(link)
		if os.IsNotExist(err) {
			t.Skip("host did not create the requested link")
		}
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Fatal("unexpected link fixture", err)
		}
		if got, _, err := a.A8DSHSnapshot(t.Context(), id); err == nil || len(got) != 0 {
			t.Fatal("followed symlink")
		}
	})
}
