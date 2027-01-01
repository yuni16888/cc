package acp

import (
	"bufio"
	"context"
	"errors"
	"os"
	"sort"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

var errDSHRecent = errors.New("无法确定最近使用的 DS 会话，请手动选择")

// A8RecentSessions keeps ACP's project and subagent filters. DSH 0.4.0
// exposes creation order only. Use the v4 journal's last write as a hint
// for activity, never the title cache, project directory or a write lease.
func (a *Agent) A8RecentSessions(ctx context.Context) ([]core.AgentSessionInfo, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !a.dsh {
		return nil, errDSHRecent
	}
	items, err := a.ListSessions(ctx)
	if err != nil {
		return nil, err
	}
	if a.listUnsupported.Load() {
		return nil, errDSHRecent
	}
	return a.dshOrderRecent(ctx, items)
}

func (a *Agent) dshOrderRecent(ctx context.Context, items []core.AgentSessionInfo) ([]core.AgentSessionInfo, error) {
	if len(items) == 0 {
		return nil, ctx.Err()
	}
	// Bound cold-start work. A partial scan could select the wrong session.
	if len(items) > 4096 {
		return nil, errDSHRecent
	}
	root, work := a.dshOpenHome(items[0].ID)
	if root == nil {
		return nil, errDSHRecent
	}
	defer func() { _ = root.Close() }()
	for i := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		stamp := dshLogActivity(root, work, items[i].ID)
		if stamp.IsZero() || stamp.After(time.Now().Add(time.Minute)) {
			return nil, errDSHRecent
		}
		items[i].ModifiedAt = stamp
	}
	sort.SliceStable(items, func(i, j int) bool {
		return items[i].ModifiedAt.After(items[j].ModifiedAt)
	})
	return items, ctx.Err()
}

func dshLogActivity(root *os.Root, work, id string) time.Time {
	f, info, err := dshOpenLog(root, work, id)
	if err != nil {
		return time.Time{}
	}
	defer func() { _ = f.Close() }()
	// Read just the identity header even for very large persisted sessions.
	r, closeReader, err := dshLogReader(f, info, 1<<20)
	if err != nil {
		return time.Time{}
	}
	defer closeReader()
	scan := bufio.NewScanner(r)
	scan.Buffer(nil, 256<<10)
	if !scan.Scan() || !dshValidHeader(scan.Bytes(), work, id) {
		return time.Time{}
	}
	return info.ModTime()
}
