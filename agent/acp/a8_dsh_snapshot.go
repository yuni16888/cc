package acp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/chenhg5/cc-connect/core"
	"github.com/klauspost/compress/zstd"
)

var errDSHSnapshot = errors.New("无法读取当前项目的 DS 会话记录")

// Match @deepseek-ai/dsh-session-persistence-jsonl's format.ts. JS indexes
// UTF-16 code units. Project keys are lossy, so the header remains mandatory.
func dshSegment(s string, project bool) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	slash := false
	for _, c := range utf16.Encode([]rune(s)) {
		if project && (c == '/' || c == '\\' || c == ':') {
			if !slash {
				b.WriteByte('-')
			}
			slash = true
			continue
		}
		slash = false
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' && s != "." && s != ".." {
			b.WriteByte(byte(c))
		} else {
			b.WriteByte('~')
			for _, shift := range []uint{12, 8, 4, 0} {
				b.WriteByte(hex[(c>>shift)&15])
			}
		}
	}
	if !project {
		return b.String()
	}
	slug := strings.TrimLeft(b.String(), "-")
	if slug == "" {
		slug = "root"
	}
	return "--" + slug[:min(len(slug), 251)] + "--"
}

func dshLocalPath(p string) bool {
	return filepath.IsAbs(p) && len(filepath.VolumeName(p)) <= 2 &&
		!strings.HasPrefix(p, "//") && !strings.HasPrefix(p, `\\`) &&
		filepath.Clean(p) == p
}

func dshSnapshotProject(want, got string) bool {
	if !dshLocalPath(got) {
		return false
	}
	if want == got {
		return true
	}
	if runtime.GOOS != "windows" || !strings.EqualFold(want, got) {
		return false
	}
	a, err := os.Stat(want)
	if err != nil || !a.IsDir() {
		return false
	}
	b, err := os.Stat(got)
	return err == nil && os.SameFile(a, b)
}

func (a *Agent) dshOpenHome(id string) (*os.Root, string) {
	a.mu.RLock()
	enabled, work, home := a.dsh, a.workDir, a.staticEnv["DSH_HOME"]
	a.mu.RUnlock()
	if !enabled || !validDSHSessionID(id) || !dshLocalPath(work) {
		return nil, ""
	}
	if home == "" {
		home = os.Getenv("DSH_HOME")
	}
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			return nil, ""
		}
		home = filepath.Join(user, ".dsh")
	}
	if !dshLocalPath(home) {
		return nil, ""
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return nil, ""
	}
	return root, work
}

// A8DSHSnapshot inspects a bounded read-only view of one v4 native log.
// No ACP process is started, no lock is requested, no log is migrated.
func (a *Agent) A8DSHSnapshot(ctx context.Context, id string) ([]core.HistoryEntry, string, error) {
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	root, work := a.dshOpenHome(id)
	if root == nil {
		return nil, "", errDSHSnapshot
	}
	defer func() { _ = root.Close() }()
	f, info, err := dshOpenLog(root, work, id)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()
	if info.Size() > 16<<20 {
		return nil, "", errDSHSnapshot
	}
	r, closeReader, err := dshLogReader(f, info, info.Size())
	if err != nil {
		return nil, "", err
	}
	defer closeReader()
	return dshReadSnapshot(ctx, r, work, id)
}

// Reject malformed compressed logs rather than treating a stale plaintext
// generation as authoritative. The caller owns the returned file.
func dshOpenLog(root *os.Root, work, id string) (*os.File, os.FileInfo, error) {
	if !validDSHSessionID(id) {
		return nil, nil, errDSHSnapshot
	}
	var dir string
	for _, segment := range []string{"sessions", dshSegment(work, true), dshSegment(id, false)} {
		dir = filepath.Join(dir, segment)
		info, err := root.Lstat(dir)
		if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, errDSHSnapshot
		}
	}
	for _, file := range []string{"session.v4.jsonl.zstd", "session.v4.jsonl"} {
		path := filepath.Join(dir, file)
		info, err := root.Lstat(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
			return nil, nil, errDSHSnapshot
		}
		f, err := root.Open(path)
		if err != nil {
			return nil, nil, errDSHSnapshot
		}
		opened, err := f.Stat()
		if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) || opened.Size() <= 0 {
			_ = f.Close()
			return nil, nil, errDSHSnapshot
		}
		return f, opened, nil
	}
	return nil, nil, errDSHSnapshot
}

func dshLogReader(f *os.File, info os.FileInfo, limit int64) (io.Reader, func(), error) {
	r := io.LimitReader(f, min(limit, info.Size()))
	if !strings.HasSuffix(info.Name(), ".zstd") {
		return r, func() {}, nil
	}
	dec, err := zstd.NewReader(r, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(32<<20), zstd.WithDecoderMaxWindow(16<<20))
	if err != nil {
		return nil, nil, errDSHSnapshot
	}
	return dec, dec.Close, nil
}

type dshPublicMessage struct {
	Role    string
	Source  struct{ Kind string }
	Content []struct{ Type, Text string }
}

func dshValidHeader(line []byte, work, id string) bool {
	var header struct {
		Type, ID, Cwd, Origin string
		Version               int
		DelegationDepth       *int
		CreatedAt             int64
		IsSeeded              *bool
	}
	return json.Unmarshal(line, &header) == nil && header.Type == "session" && header.Version == 4 && header.ID == id &&
		header.CreatedAt > 0 && header.IsSeeded != nil && header.DelegationDepth != nil && *header.DelegationDepth == 0 &&
		header.Origin != "subagent" && dshSnapshotProject(work, header.Cwd)
}

func dshReadSnapshot(ctx context.Context, r io.Reader, work, id string) ([]core.HistoryEntry, string, error) {
	input := &io.LimitedReader{R: r, N: (64 << 20) + 1}
	scan := bufio.NewScanner(input)
	scan.Buffer(make([]byte, 64<<10), 4<<20)
	if !scan.Scan() || !dshValidHeader(scan.Bytes(), work, id) {
		return nil, "", errDSHSnapshot
	}
	var out []core.HistoryEntry
	var publicSeq []int
	// The official v4 journal replaces *positions* in the current surface.
	// After compaction the first node can have a larger seq than the last.
	// Track only node IDs and links, plus the four recent public messages.
	type node struct {
		seq        int
		prev, next *node
	}
	active := make(map[int]*node)
	var tail *node
	var phase string
	for seq := 0; scan.Scan(); seq++ {
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		var e struct {
			Type            string
			SurfaceOp       json.RawMessage
			SourceEventSeqs []int
			Seq             *int
			Time            int64
			Data            json.RawMessage
		}
		if seq >= 200000 || json.Unmarshal(scan.Bytes(), &e) != nil || e.Seq == nil || *e.Seq != seq || e.Time <= 0 || e.Type == "session" {
			return nil, "", errDSHSnapshot
		}
		switch e.Type {
		case "system/message", "developer/message", "user/message", "assistant/message", "tool/result":
			n := &node{seq: seq}
			if string(e.SurfaceOp) == `"append"` {
				n.prev = tail
			} else {
				var op struct {
					Op               string
					StartSeq, EndSeq *int
				}
				decoder := json.NewDecoder(strings.NewReader(string(e.SurfaceOp)))
				decoder.DisallowUnknownFields()
				if decoder.Decode(&op) != nil || op.Op != "replace" || op.StartSeq == nil || op.EndSeq == nil ||
					e.Type == "assistant/message" || len(e.SourceEventSeqs) > seq {
					return nil, "", errDSHSnapshot
				}
				first, last := active[*op.StartSeq], active[*op.EndSeq]
				if first == nil || last == nil {
					return nil, "", errDSHSnapshot
				}
				sources := make(map[int]bool, len(e.SourceEventSeqs))
				for _, source := range e.SourceEventSeqs {
					if source < 0 || source >= seq || sources[source] {
						return nil, "", errDSHSnapshot
					}
					sources[source] = true
				}
				for p := first; ; p = p.next {
					if p == nil || !sources[p.seq] {
						return nil, "", errDSHSnapshot
					}
					delete(active, p.seq)
					if p == last {
						break
					}
				}
				n.prev, n.next = first.prev, last.next
			}
			active[seq] = n
			if n.prev != nil {
				n.prev.next = n
			}
			if n.next != nil {
				n.next.prev = n
			} else {
				tail = n
			}
			if string(e.SurfaceOp) != `"append"` {
				// Never display replacement payloads such as generated summaries.
				continue
			}
		}
		switch e.Type {
		case "turn/start":
			phase = "task_started"
		case "turn/end":
			var end struct{ Reason struct{ Kind string } }
			if json.Unmarshal(e.Data, &end) != nil {
				return nil, "", errDSHSnapshot
			}
			switch end.Reason.Kind {
			case "completed":
				phase = "task_complete"
			case "aborted", "interrupted", "blocked", "error", "max-tokens":
				phase = "turn_aborted"
			default:
				phase = ""
			}
		case "user/message", "assistant/message":
			var msg dshPublicMessage
			if e.Type == "user/message" {
				if json.Unmarshal(e.Data, &msg) != nil || msg.Role != "user" || msg.Source.Kind != "user" {
					continue
				}
			} else {
				var data struct{ Message dshPublicMessage }
				if json.Unmarshal(e.Data, &data) != nil || data.Message.Role != "assistant" || data.Message.Source.Kind != "model" {
					continue
				}
				msg = data.Message
			}
			var parts []string
			for _, block := range msg.Content {
				if block.Type == "text" && block.Text != "" {
					parts = append(parts, block.Text)
				}
			}
			body := strings.TrimSpace(strings.Join(parts, "\n\n"))
			if body == "" {
				continue
			}
			if utf8.RuneCountInString(body) > 4096 {
				body = string([]rune(body)[:4095]) + "…"
			}
			if len(out) == 4 {
				out = out[1:]
				publicSeq = publicSeq[1:]
			}
			publicSeq = append(publicSeq, seq)
			out = append(out, core.HistoryEntry{Role: msg.Role, Content: body, Timestamp: time.UnixMilli(e.Time)})
		}
	}
	if scan.Err() != nil || input.N <= 0 {
		return nil, "", errDSHSnapshot
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	visible := out[:0]
	for i, n := range publicSeq {
		if active[n] != nil {
			visible = append(visible, out[i])
		}
	}
	return visible, phase, nil
}
