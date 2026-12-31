package claudecode

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Claude's project key replaces non-ASCII characters with dashes. Two
// different Chinese directories can therefore share a native transcript
// directory. A8 only offers sessions whose original cwd matches the project.
func a8SessionBelongs(projectDir, id, workDir string) bool {
	if projectDir == "" || !filepath.IsLocal(id) || filepath.Base(id) != id || strings.ContainsAny(id, "/\\:") || strings.HasPrefix(id, "-") {
		return false
	}
	path := filepath.Join(projectDir, id+".jsonl")
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), maxSessionJSONLLineSize)
	for scanner.Scan() {
		var entry struct {
			CWD string `json:"cwd"`
			ID  string `json:"sessionId"`
		}
		if json.Unmarshal(scanner.Bytes(), &entry) != nil || entry.CWD == "" {
			continue
		}
		if entry.ID != id || !filepath.IsAbs(entry.CWD) {
			return false
		}
		first, second := filepath.Clean(entry.CWD), filepath.Clean(workDir)
		return first == second || runtime.GOOS == "windows" && strings.EqualFold(first, second)
	}
	return false
}

// A8RequireResume preserves the binding when a project or history is unavailable.
func (a *Agent) A8RequireResume() bool { return a.policy.a8 }
