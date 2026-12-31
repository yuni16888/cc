package codex

import (
	"encoding/json"
	"fmt"
	"github.com/chenhg5/cc-connect/core"
	"strings"
)

func (s *appServerSession) SetA8Progress(on bool) { s.a8Progress.Store(on) }

// Accept only the public structured plan for the current thread and turn.
// No reasoning item, text delta or private message is used as a plan.
func (s *appServerSession) a8Plan(method string, raw json.RawMessage) {
	if !s.a8Progress.Load() {
		return
	}
	var update struct {
		ThreadID    string
		TurnID      string
		Explanation string
		Plan        []struct{ Step, Status string }
	}
	if json.Unmarshal(raw, &update) != nil || update.TurnID == "" || update.ThreadID == "" || len(update.Plan) == 0 || !s.acceptsTurnNotification(method, update.ThreadID, update.TurnID) {
		return
	}
	var lines strings.Builder
	fmt.Fprintf(&lines, "计划 · %d 项", len(update.Plan))
	for _, item := range update.Plan {
		mark := "·"
		switch item.Status {
		case "completed":
			mark = "✅"
		case "inProgress", "in_progress":
			mark = "🔄"
		case "pending":
			mark = "⏳"
		}
		fmt.Fprintf(&lines, "\n%s %s", mark, item.Step)
	}
	if update.Explanation != "" {
		lines.WriteString("\n" + update.Explanation)
	}
	s.emit(core.Event{Type: core.EventA8Progress, Content: lines.String()})
}
