package codex

import (
	"github.com/chenhg5/cc-connect/core"
	"strings"
	"testing"
)

func TestA8TaskPublicPlan(t *testing.T) {
	s, _ := newSendTestSession(t, "t1", "progress")
	raw := `{"threadId":"thread-1","turnId":"t1","plan":[{"step":"build","status":"inProgress"}]}`
	s.handleNotification("turn/plan/updated", []byte(raw))
	s.SetA8Progress(true)
	s.handleNotification("turn/plan/updated", []byte(strings.Replace(raw, "t1", "t2", 1)))
	if len(s.events) > 0 {
		t.Fatal("unexpected plan")
	}
	s.handleNotification("turn/plan/updated", []byte(raw))
	s.flushPendingAsThinking()
	for _, want := range []string{"🔄 build", "progress"} {
		select {
		case ev := <-s.events:
			if ev.Type != core.EventA8Progress || !strings.Contains(ev.Content, want) {
				t.Fatal(ev)
			}
		default:
			t.Fatal("event missing")
		}
	}
}
