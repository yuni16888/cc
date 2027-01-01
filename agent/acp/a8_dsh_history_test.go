package acp

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

// Respond synchronously on the existing JSON-RPC transport. A probe is
// permitted to list metadata, not allocate or resume a session.
type dshListResponder struct {
	t     *testing.T
	tr    *transport
	cwd   string
	pages []acpSessionListResult
	calls int
}

func (r *dshListResponder) Write(b []byte) (int, error) {
	var req struct {
		ID     int
		Method string
		Params struct{ Cwd, Cursor string }
	}
	if err := json.Unmarshal(b, &req); err != nil {
		r.t.Fatal(err)
	}
	prev := ""
	if r.calls != 0 {
		prev = r.pages[r.calls-1].NextCursor
	}
	if r.calls >= len(r.pages) || req.Method != "session/list" || req.Params.Cwd != r.cwd || req.Params.Cursor != prev {
		r.t.Fatalf("unexpected request %s", b)
	}
	resp, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": r.pages[r.calls]})
	if err != nil {
		r.t.Fatal(err)
	}
	r.calls++
	r.tr.dispatchLine(resp)
	return len(b), nil
}

func TestA8DSHSessionListPages(t *testing.T) {
	cwd := t.TempDir()
	first := acpSessionListEntry{SessionID: "01234567-89ab-cdef-abcd-0123456789ab", Cwd: cwd, Title: "must not read message bodies"}
	second := acpSessionListEntry{SessionID: "旧记录", Cwd: cwd}
	responder := &dshListResponder{t: t, cwd: cwd, pages: []acpSessionListResult{
		{Sessions: []acpSessionListEntry{first, {SessionID: "foreign", Cwd: t.TempDir()}, {SessionID: "empty"}, {SessionID: "unsafe", Cwd: filepath.Base(cwd)}, {SessionID: "__continue__", Cwd: cwd}, {SessionID: "bad\nid", Cwd: cwd}}, NextCursor: "cursor-2"},
		{Sessions: []acpSessionListEntry{first, second}},
	}}
	responder.tr = newTransport(nil, responder, nil, nil)
	got, err := probeDSHSessions(t.Context(), responder.tr, cwd)
	if err != nil || len(got) != 2 || got[0].ID != first.SessionID || got[0].Summary != "DS · 01234567…89ab" || got[1].ID != second.SessionID || responder.calls != 2 {
		t.Fatalf("sessions=%+v calls=%d err=%v", got, responder.calls, err)
	}
	// Generic ACP retains upstream one-page behavior.
	responder.calls = 0
	entries, err := probeListSessions(t.Context(), responder.tr, cwd)
	if err != nil || responder.calls != 1 || entries[0].Title != first.Title {
		t.Fatalf("generic ACP changed: %+v %v", entries, err)
	}
}

func TestA8DSHSessionListStops(t *testing.T) {
	cwd := t.TempDir()
	page := acpSessionListResult{Sessions: []acpSessionListEntry{}, NextCursor: "cycle"}
	r := &dshListResponder{t: t, cwd: cwd, pages: []acpSessionListResult{page, page}}
	r.tr = newTransport(nil, r, nil, nil)
	if _, err := probeDSHSessions(t.Context(), r.tr, cwd); err == nil || r.calls != 2 {
		t.Fatalf("cycle not rejected: calls=%d err=%v", r.calls, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := probeDSHSessions(ctx, r.tr, cwd); err != context.Canceled {
		t.Fatalf("cancellation not observed: %v", err)
	}
}
