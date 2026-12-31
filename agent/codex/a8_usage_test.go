package codex

import (
	"fmt"
	"testing"

	"github.com/chenhg5/cc-connect/core"
)

func TestA8UsageThreadDeltas(t *testing.T) {
	s, _ := newSendTestSession(t, "")
	s.a8Usage.known = true // thread/start
	start := func(id string) {
		s.handleNotification("turn/started", []byte(fmt.Sprintf(`{"threadId":"thread-1","turn":{"id":%q}}`, id)))
	}
	count := func(i, o, c int) string {
		return fmt.Sprintf(`{"totalTokens":%d,"inputTokens":%d,"outputTokens":%d,"cachedInputTokens":%d}`, i+o, i, o, c)
	}
	update := func(id, total, last string) {
		s.handleNotification("thread/tokenUsage/updated", []byte(fmt.Sprintf(`{"threadId":"thread-1","turnId":%q,"tokenUsage":{"total":%s,"last":%s,"modelContextWindow":1000}}`, id, total, last)))
	}
	finish := func(input, output, cached int) {
		t.Helper()
		s.completeTurn()
		select {
		case got := <-s.events:
			if got.Type != core.EventResult || got.InputTokens != input || got.OutputTokens != output || got.CacheReadInputTokens != cached {
				t.Fatalf("unexpected usage %+v", got)
			}
		default:
			t.Fatal("missing terminal result")
		}
	}
	start("t1")
	update("t1", count(20, 4, 5), count(20, 4, 5))
	update("t1", count(20, 4, 5), count(20, 4, 5))
	update("t1", count(60, 7, 11), count(40, 3, 6))
	finish(49, 7, 11)
	start("t2")
	update("stale", count(1300, 500, 0), count(1300, 500, 0))
	update("t2", count(87, 17, 14), count(27, 10, 3))
	finish(24, 10, 3)
	s.a8Usage = a8TurnUsage{} // thread/resume
	start("t3")
	update("t3", count(500, 200, 120), count(5, 2, 1))
	finish(0, 0, 0)
	start("t4")
	update("t4", count(508, 203, 124), count(8, 3, 4))
	finish(4, 3, 4)
	start("t5")
	update("t5", count(700, 450, 135), count(8, 3, 4))
	finish(0, 0, 0)
	start("t6")
	update("t6", "{}", count(6, 2, 1))
	finish(0, 0, 0)
	if usage := s.GetContextUsage(); usage == nil || usage.InputTokens != 6 {
		t.Fatal("last snapshot should remain available for context")
	}
}
