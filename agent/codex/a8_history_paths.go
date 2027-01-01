package codex

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// The transcript is untrusted input. Never probe a remote path or an
// unrelated directory just to discover whether it aliases the project.
func a8HistoryMatchesProject(project, recorded string) bool {
	if runtime.GOOS != "windows" {
		return filepath.IsAbs(project) && filepath.IsAbs(recorded) && !strings.Contains("/"+recorded+"/", "/../") && filepath.Clean(project) == filepath.Clean(recorded)
	}
	project, recorded = a8LocalDrivePath(project), a8LocalDrivePath(recorded)
	if project == "" || !strings.EqualFold(project, recorded) {
		return false
	}
	if project == recorded {
		return true
	}
	// Windows can enable case-sensitive directories. Verify aliases against
	// actual file identity before accepting a case-only difference.
	expected, err := os.Stat(project)
	if err != nil || !expected.IsDir() {
		return false
	}
	actual, err := os.Stat(recorded)
	return err == nil && os.SameFile(expected, actual)
}

// Accept plain and extended local drive paths. Reject UNC, device names,
// drive-relative paths, alternate streams and ambiguous parent segments.
func a8LocalDrivePath(raw string) string {
	s := strings.ReplaceAll(raw, "/", `\`)
	s = strings.TrimPrefix(s, `\\?\`)
	if len(s) < 4 || (s[0]|0x20) < 'a' || (s[0]|0x20) > 'z' || s[1:3] != `:\` || strings.ContainsAny(s[3:], ":*?\"<>|\x00") {
		return ""
	}
	parts := []string{s[:2]}
	for _, part := range strings.Split(s[3:], `\`) {
		if part == "" {
			continue
		}
		if strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return ""
		}
		parts = append(parts, part)
	}
	if len(parts) < 2 {
		return ""
	}
	return strings.Join(parts, `\`)
}
