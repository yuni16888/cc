package codex

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/chenhg5/cc-connect/core"
	"github.com/google/uuid"
)

var errA8Snapshot = errors.New("无法确认该 Codex 会话属于当前项目，或本地记录暂不可读")

// A8CodexSnapshot reads one local rollout, never starts or resumes an agent.
// The caller owns the chat-to-session binding. Here we verify the native ID,
// project and top-level source on the same handle used to read the tail.
func (a *Agent) A8CodexSnapshot(ctx context.Context, id string) ([]core.HistoryEntry, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	a.mu.RLock()
	enabled, work, home := a.readOnlyCatalog, a.workDir, a.codexHome
	prefixes := append([]string(nil), a.ignoreSessionPrefixes...)
	a.mu.RUnlock()
	if !enabled || !filepath.IsAbs(work) || id == "" || id == core.ContinueSession || len(id) > 128 || strings.ContainsAny(id, "/\\:*?\x00") {
		return nil, "", errA8Snapshot
	}
	home = resolveCodexHomeDir(home)
	if !filepath.IsAbs(home) {
		return nil, "", errA8Snapshot
	}
	root, err := os.OpenRoot(filepath.Join(home, "sessions"))
	if err != nil {
		return nil, "", errA8Snapshot
	}
	defer func() { _ = root.Close() }()
	path := a8SnapshotFile(ctx, root, id)
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	if path == "" {
		return nil, "", errA8Snapshot
	}
	f, err := root.Open(path)
	if err != nil {
		return nil, "", errA8Snapshot
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, "", errA8Snapshot
	}
	head := bufio.NewScanner(io.LimitReader(f, codexRolloutTailBytes))
	head.Buffer(make([]byte, 16384), int(codexRolloutTailBytes))
	var meta struct {
		Type    string
		Payload struct {
			ID, Cwd string
			Source  json.RawMessage
		}
	}
	if !head.Scan() || json.Unmarshal(head.Bytes(), &meta) != nil || meta.Type != "session_meta" || meta.Payload.ID != id || isSubagentSessionSource(meta.Payload.Source) || !a8HistoryMatchesProject(work, meta.Payload.Cwd) {
		return nil, "", errA8Snapshot
	}
	start := max(0, info.Size()-codexRolloutTailBytes)
	buf := make([]byte, info.Size()-start)
	if _, err = f.ReadAt(buf, start); err != nil {
		return nil, "", errA8Snapshot
	}
	if start > 0 {
		// Discard the first partial record, including a possible oversized tool result.
		_, buf, _ = bytes.Cut(buf, []byte{'\n'})
	}
	return a8SnapshotEvents(ctx, buf, prefixes)
}

// Native UUIDv7 threads normally live under their creation date. Limit the
// fallback scan for old or moved threads, and never walk directory links.
func a8SnapshotFile(ctx context.Context, root *os.Root, id string) string {
	budget := 8192
	var best string
	var visit func(string, int)
	visit = func(dir string, remaining int) {
		if budget <= 0 || ctx.Err() != nil {
			return
		}
		d, err := root.Open(dir)
		if err != nil {
			return
		}
		defer func() { _ = d.Close() }()
		for budget > 0 && ctx.Err() == nil {
			batch, err := d.ReadDir(min(budget, 128))
			budget -= len(batch)
			for _, item := range batch {
				name := item.Name()
				if item.IsDir() && remaining > 0 {
					visit(filepath.Join(dir, name), remaining-1)
					continue
				}
				matches := name == id+".jsonl" || strings.HasPrefix(name, "rollout-") && strings.HasSuffix(name, "-"+id+".jsonl")
				if !item.Type().IsRegular() || !matches {
					continue
				}
				if p := filepath.Join(dir, name); p > best {
					best = p
				}
			}
			if err != nil {
				return
			}
		}
	}
	if u, err := uuid.Parse(id); err == nil && u.Version() == 7 {
		day := time.Unix(u.Time().UnixTime()).Local().Format("2006/01/02")
		visit(filepath.FromSlash(day), 0)
	}
	if best == "" {
		visit(".", 3)
	}
	return best
}

// Codex 0.180.0 persists public messages as response_item/message, and
// turn lifecycle markers as event_msg. Never include raw event payloads,
// reasoning, tool I/O, developer messages or injected environment context.
func a8SnapshotEvents(ctx context.Context, tail []byte, prefixes []string) ([]core.HistoryEntry, string, error) {
	var status string
	var out []core.HistoryEntry
	for len(tail) > 0 && (len(out) < 4 || status == "") {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		i := bytes.LastIndexByte(tail, '\n')
		line := bytes.TrimSpace(tail[i+1:])
		tail = tail[:max(i, 0)]
		if len(line) == 0 {
			continue
		}
		var row struct {
			Type, Timestamp string
			Payload         struct {
				Type, Role, Phase string
				Content           []struct{ Type, Text string }
			}
		}
		// A second process may still be writing the last JSONL line.
		if json.Unmarshal(line, &row) != nil {
			continue
		}
		item := row.Payload
		if row.Type == "event_msg" && status == "" {
			switch item.Type {
			case "task_started", "task_complete", "turn_aborted":
				status = item.Type
			}
		}
		if len(out) >= 4 || row.Type != "response_item" || item.Type != "message" || item.Phase != "" && item.Phase != "commentary" && item.Phase != "final_answer" {
			continue
		}
		var parts []string
		for _, part := range item.Content {
			if item.Role == "user" && part.Type == "input_text" && isUserPrompt(part.Text, prefixes) || item.Role == "assistant" && part.Type == "output_text" && strings.TrimSpace(part.Text) != "" {
				parts = append(parts, part.Text)
			}
		}
		if len(parts) > 0 {
			body := strings.Join(parts, "\n")
			if item.Role == "user" {
				for _, mode := range []string{"single", "auto", "parallel"} {
					body = strings.TrimSuffix(body, "\n\n"+a8TeamHint(mode))
				}
			}
			out = append(out, core.HistoryEntry{Role: item.Role, Content: body, Timestamp: parseCodexTimestamp(row.Timestamp)})
		}
	}
	for l, r := 0, len(out)-1; l < r; l, r = l+1, r-1 {
		out[l], out[r] = out[r], out[l]
	}
	return out, status, nil
}
