package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestA8ClaudeChineseProjectCollision(t *testing.T) {
	root, store := t.TempDir(), t.TempDir()
	first, second := filepath.Join(root, "甲"), filepath.Join(root, "乙")
	if encodeClaudeProjectKey(first) != encodeClaudeProjectKey(second) {
		t.Fatal("expected matching project keys")
	}
	data, _ := json.Marshal(map[string]string{"sessionId": "native-id", "cwd": first})
	if err := os.WriteFile(filepath.Join(store, "native-id.jsonl"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if !a8SessionBelongs(store, "native-id", first) || a8SessionBelongs(store, "native-id", second) || a8SessionBelongs(store, "../native-id", first) {
		t.Fatal("session isolation failed")
	}
}
