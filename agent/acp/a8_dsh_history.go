package acp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/chenhg5/cc-connect/core"
)

func validDSHSessionID(id string) bool {
	return len(id) > 0 && len(id) <= 256 && id != core.ContinueSession &&
		id != "." && id != ".." && strings.TrimSpace(id) == id &&
		!strings.ContainsAny(id, "/\\:") && strings.IndexFunc(id, unicode.IsControl) < 0
}

// DSH's session/list filters out subagents, sorts by creation and, as of
// 0.4.0-rc.2, returns just sessionId and cwd. Follow its opaque nextCursor
// on the same probe. Never open a session or read the transcript for a label.
func probeDSHSessions(ctx context.Context, tr *transport, cwd string) ([]core.AgentSessionInfo, error) {
	root, err := os.Stat(cwd)
	if err != nil || !root.IsDir() || !filepath.IsAbs(cwd) {
		return nil, errors.New("DeepSeek Harness 项目目录不可用")
	}
	const maxPages, maxSessions = 256, 25000
	seen := make(map[string]bool)
	cursors := make(map[string]bool)
	var out []core.AgentSessionInfo
	cursor := ""
	total := 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		page, err := probeSessionPage(ctx, tr, cwd, cursor)
		if err != nil || page == nil || page.Sessions == nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, errors.New("DeepSeek Harness 无法读取会话列表，请检查 ACP 版本和配置")
		}
		total += len(page.Sessions)
		if total > maxSessions {
			return nil, errors.New("DeepSeek Harness 项目会话过多")
		}
		for _, entry := range page.Sessions {
			id := entry.SessionID
			if seen[id] || !validDSHSessionID(id) {
				continue
			}
			if entry.Cwd != cwd {
				// Match the physical project, including Windows case variants.
				// Do not probe network paths supplied in session metadata.
				if !filepath.IsAbs(entry.Cwd) || len(filepath.VolumeName(entry.Cwd)) > 2 || strings.HasPrefix(entry.Cwd, "//") {
					continue
				}
				dir, err := os.Stat(entry.Cwd)
				if err != nil || !os.SameFile(root, dir) {
					continue
				}
			}
			seen[id] = true
			label := id
			if r := []rune(id); len(r) > 16 {
				label = string(r[:8]) + "…" + string(r[len(r)-4:])
			}
			out = append(out, core.AgentSessionInfo{ID: id, Summary: "DS · " + label})
		}
		cursor = page.NextCursor
		if cursor == "" {
			return out, nil
		}
		if len(cursor) > 4096 || len(cursors) >= maxPages-1 || cursors[cursor] {
			return nil, errors.New("DeepSeek Harness 会话分页超出范围或重复")
		}
		cursors[cursor] = true
	}
}
