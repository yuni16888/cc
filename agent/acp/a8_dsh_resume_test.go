package acp

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/core"
)

func TestA8DSHResumeNoFallback(t *testing.T) {
	unsupported := initializeResult(true, false, true)
	nullCap := initializeResult(true, true, true)
	nullCap["agentCapabilities"].(map[string]any)["sessionCapabilities"].(map[string]any)["resume"] = nil
	supported := initializeResult(false, true, true)
	for _, tc := range []struct {
		name, id     string
		init, result any
		calls        []string
	}{
		{"missing capability", "saved", unsupported, nil, []string{"initialize"}},
		{"null capability", "saved", nullCap, nil, []string{"initialize"}},
		{"locked or wrong project", "saved", supported, nil, []string{"initialize", "session/resume"}},
		{"mismatched ID", "saved", supported, map[string]string{"sessionId": "foreign"}, []string{"initialize", "session/resume"}},
		{"null acknowledgement", "saved", supported, json.RawMessage("null"), []string{"initialize", "session/resume"}},
		{"empty acknowledgement", "saved", supported, map[string]any{}, []string{"initialize", "session/resume"}},
		{"bad new ID", "", supported, map[string]string{"sessionId": "../other"}, []string{"initialize", "session/new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tr, srv, cancel := startACPScriptedServer(t, []any{tc.init, tc.result}[:len(tc.calls)])
			defer cancel()
			s := newHandshakeTestSession(tr)
			s.dsh = &dshCatalog{}
			if err := s.handshake(tc.id, ""); err == nil || s.CurrentSessionID() != "" {
				t.Fatal("invalid session accepted", err, s.CurrentSessionID())
			}
			if got := srv.called(); !reflect.DeepEqual(got, tc.calls) {
				t.Fatal("unexpected methods", got)
			}
		})
	}
	for _, id := range []string{"..", "../other", core.ContinueSession, "bad\nvalue"} {
		s := newHandshakeTestSession(nil)
		s.dsh = &dshCatalog{}
		if s.handshake(id, "") == nil {
			t.Fatal("attempted to resume", id)
		}
	}
}

func TestA8DSHResumeNoHistoryReplay(t *testing.T) {
	tr, srv, cancel := startACPScriptedServer(t, []any{
		initializeResult(false, true, true),
		map[string]any{"configOptions": []any{}}, // DSH 0.4 does not echo the ID.
		map[string]any{"stopReason": "end_turn"},
	})
	defer cancel()
	s := newHandshakeTestSession(tr)
	s.ctx, s.cancel = context.WithTimeout(context.Background(), 3*time.Second)
	defer s.cancel()
	s.alive.Store(true)
	s.dsh = &dshCatalog{}
	if err := s.handshake("saved", ""); err != nil || s.CurrentSessionID() != "saved" {
		t.Fatal("did not resume the requested id", err, s.CurrentSessionID())
	}
	update := json.RawMessage(`{"sessionId":"saved","update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"old"}}}`)
	for i := 0; i < 256; i++ {
		s.onNotification("session/update", update)
	}
	if len(s.events) != 0 {
		t.Fatal("history replay delivered to Telegram")
	}
	if err := s.Send("continue", "", nil, nil); err != nil {
		t.Fatal(err)
	}
	ev := <-s.events
	if ev.Type != core.EventResult || ev.SessionID != "saved" || srv.calledMethod("session/new") {
		t.Fatal("wrong response", ev, srv.called())
	}
}

func TestA8DSHCloseOnHandoff(t *testing.T) {
	for _, ok := range []bool{true, false} {
		init := initializeResult(false, true, true)
		init["agentCapabilities"].(map[string]any)["sessionCapabilities"].(map[string]any)["close"] = map[string]any{}
		var closeReply any
		if ok {
			closeReply = map[string]any{}
		}
		tr, srv, cancel := startACPScriptedServer(t, []any{init, map[string]any{"configOptions": []any{}}, closeReply})
		s := newHandshakeTestSession(tr)
		s.ctx, s.cancel = context.WithTimeout(context.Background(), 3*time.Second)
		s.alive.Store(true)
		s.dsh = &dshCatalog{}
		if err := s.handshake("saved", ""); err != nil {
			cancel()
			s.cancel()
			t.Fatal(err)
		}
		first, second := s.Close(), s.Close()
		cancel()
		if (first == nil) != ok || (second == nil) != ok || s.Alive() || !reflect.DeepEqual(srv.called(), []string{"initialize", "session/resume", "session/close"}) {
			t.Fatal("handoff close", ok, first, second, srv.called())
		}
	}
}
