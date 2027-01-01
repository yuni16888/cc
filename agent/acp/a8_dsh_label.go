package acp

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

// A8DSHLabel is a display hint for an already authorized session/list item.
// Only ACP and desktop native UUID keys are eligible. The cache can be
// missing or stale, so its contents never select a project or a session.
func (a *Agent) A8DSHLabel(id string) string {
	key := strings.TrimPrefix(id, "session-")
	u, err := uuid.Parse(key)
	if err != nil || u.String() != key || u.Version() != 4 || u.Variant() != uuid.RFC4122 {
		return ""
	}
	root, work := a.dshOpenHome(id)
	if root == nil {
		return ""
	}
	defer func() { _ = root.Close() }()
	var dir string
	for _, part := range []string{"storages", "session_projcache", "sessions"} {
		dir = filepath.Join(dir, part)
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return ""
		}
	}
	const limit = 1 << 20
	path := filepath.Join(dir, id+".json")
	info, err := root.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > limit {
		return ""
	}
	f, err := root.Open(path)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil || int64(len(data)) != info.Size() {
		return ""
	}
	// packages/session/session-projection-cache/src/spec.ts. Decode only
	// the title unit and the identity fields; never fall back to a message.
	var cache struct {
		Version int
		Record  struct {
			Identity struct {
				FormatVersion int
				CreatedAt     int64
				Cwd           string
			}
			Rows struct {
				Title struct {
					Ver int
					Seq *int64
					Val string
				}
			}
		}
	}
	if json.Unmarshal(data, &cache) != nil {
		return ""
	}
	identity, title := cache.Record.Identity, cache.Record.Rows.Title
	if cache.Version != 7 || identity.FormatVersion != 4 || identity.CreatedAt <= 0 || !dshSnapshotProject(work, identity.Cwd) ||
		title.Ver != 1 || title.Seq == nil || *title.Seq < -1 || len(title.Val) > 4096 {
		return ""
	}
	label := strings.Join(strings.Fields(title.Val), " ")
	if strings.IndexFunc(label, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return ""
	}
	if chars := []rune(label); len(chars) > 80 {
		return string(chars[:79]) + "…"
	}
	return label
}
