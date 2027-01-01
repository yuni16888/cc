package codex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestA8HistoryLocalDrivePath(t *testing.T) {
	for _, in := range []string{`C:\项目\示例`, `C:/项目//示例/`, `\\?\C:\项目\示例\`, `//?/C:/项目/示例`} {
		if got := a8LocalDrivePath(in); got != `C:\项目\示例` {
			t.Errorf("%q -> %q", in, got)
		}
	}
	for _, in := range []string{"", `C:\`, `\\host\share\项目`, `\\?\UNC\host\share`, `//host/share`, `\\.\C:\项目`, `\\?\GLOBALROOT\Device\Test`, `C:项目`, `C:\项目\..\示例`, `C:\项目:stream`, `C:\项目.\`, `C:\项目 `} {
		if got := a8LocalDrivePath(in); got != "" {
			t.Errorf("accepted %q -> %q", in, got)
		}
	}
}

func TestA8HistoryProjectScope(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "sessions")
	work := filepath.Join(home, "A8工程")
	for _, d := range []string{dir, work} {
		if err := os.Mkdir(d, 0700); err != nil {
			t.Fatal(err)
		}
	}
	add := func(id, cwd string) {
		t.Helper()
		meta := map[string]string{"id": id, "source": "vscode"}
		if cwd != "" {
			meta["cwd"] = cwd
		}
		data, _ := json.Marshal(map[string]any{"type": "session_meta", "payload": meta})
		if err := os.WriteFile(filepath.Join(dir, "rollout-"+id+".jsonl"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	add("ok", work)
	add("trail", work+string(os.PathSeparator))
	add("no-path", "")
	add("sibling", work+"2")
	add("child", filepath.Join(work, "subdir"))
	add("parent", home)
	add("remote", `\\host\share\A8工程`)
	add("relative", "A8工程")
	add("escape", work+string(os.PathSeparator)+".."+string(os.PathSeparator)+filepath.Base(work))
	expected := []string{"ok", "trail"}
	if runtime.GOOS == "windows" {
		add("long", `\\?\`+work)
		add("mixed", strings.ToLower(filepath.ToSlash(work))+"/")
		expected = append(expected, "long", "mixed")
	}
	for _, a8 := range []bool{true, false} {
		agent := &Agent{readOnlyCatalog: a8, workDir: work, codexHome: home}
		rows, err := agent.ListSessions(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		want := expected
		if !a8 {
			want = []string{"ok", "no-path"}
		}
		got := map[string]bool{}
		for _, row := range rows {
			got[row.ID] = true
		}
		if len(got) != len(want) {
			t.Fatalf("a8=%v: got %v, want %v", a8, got, want)
		}
		for _, id := range want {
			if !got[id] {
				t.Errorf("a8=%v: missing %q", a8, id)
			}
		}
	}
}
