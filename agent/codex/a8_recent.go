package codex

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/chenhg5/cc-connect/core"
)

// A8RecentSessions uses the same read-only catalog as ListSessions. Its
// timestamps are the newest rollout segment's mtime, not the UUID creation
// time, the session title index or a timestamp supplied in message content.
func (a *Agent) A8RecentSessions(ctx context.Context) ([]core.AgentSessionInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	a.mu.RLock()
	enabled, work, home := a.readOnlyCatalog, a.workDir, resolveCodexHomeDir(a.codexHome)
	prefixes := slices.Clone(a.ignoreSessionPrefixes)
	a.mu.RUnlock()
	if !enabled || !filepath.IsAbs(work) || !filepath.IsAbs(home) {
		return nil, errA8Snapshot
	}

	// A partial directory listing could automatically select an older thread.
	// Fail closed on inaccessible trees or links/special files which the
	// permissive upstream picker might otherwise try to read as transcripts.
	dir := filepath.Join(home, "sessions")
	if _, err := os.Lstat(dir); os.IsNotExist(err) {
		return nil, nil
	}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || path == dir && !d.IsDir() || strings.HasSuffix(path, ".jsonl") && !d.Type().IsRegular() {
			return errA8Snapshot
		}
		return ctx.Err()
	})
	if err != nil {
		return nil, err
	}
	index, err := os.Lstat(filepath.Join(home, "session_index.jsonl"))
	if err != nil && !os.IsNotExist(err) || err == nil && !index.Mode().IsRegular() {
		return nil, errA8Snapshot
	}

	rows, err := scanCodexSessions(work, home, false, prefixes)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rows, func(s core.AgentSessionInfo) bool {
		return s.MessageCount == 0 || s.ModifiedAt.IsZero() || s.ID == core.ContinueSession ||
			len(s.ID) > 128 || strings.TrimSpace(s.ID) != s.ID || strings.ContainsAny(s.ID, "/\\:*?\x00\r\n")
	}), nil
}
