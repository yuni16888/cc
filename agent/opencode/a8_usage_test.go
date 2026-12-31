package opencode

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/chenhg5/cc-connect/core"
)

func TestA8UsageRunSteps(t *testing.T) {
	s := &opencodeSession{events: make(chan core.Event, 8), ctx: context.Background()}
	s.textSent.Store(true)
	u := &a8RunUsage{}
	send := func(line string) {
		var raw map[string]any
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			t.Fatal(err)
		}
		s.handleRunEvent(raw, u)
	}
	start := `{"type":"step_start","sessionID":"s1"}`
	send(start)
	mid := `{"type":"step_finish","part":{"id":"first","reason":"tool-calls","tokens":{"input":20,"output":7,"reasoning":4,"cache":{"read":10,"write":2}}}}`
	send(mid)
	send(mid)
	send(start)
	send(`{"type":"step_finish","part":{"id":"end","reason":"stop","tokens":{"input":31,"output":6,"cache":{"read":4,"write":0}}}}`)
	select {
	case got := <-s.events:
		if got.Type != core.EventResult || got.InputTokens != 51 || got.OutputTokens != 13 || got.CacheReadInputTokens != 14 || got.CacheCreationInputTokens != 2 {
			t.Fatal(got)
		}
	default:
		t.Fatal("missing terminal result")
	}
	for _, bad := range []string{`{}`, `{"input":1.3,"output":3}`, `{"input":-2,"output":1}`, `{"input":2,"output":1,"cache":{}}`} {
		u = &a8RunUsage{}
		s.resultSent.Store(false)
		send(start)
		send(mid)
		send(start)
		send(`{"type":"step_finish","part":{"reason":"stop","tokens":` + bad + `}}`)
		got := <-s.events
		if got.InputTokens != 0 || got.OutputTokens != 0 || got.CacheReadInputTokens != 0 {
			t.Fatal("partial usage", got)
		}
	}
}
