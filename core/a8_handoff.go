package core

import "time"

// SetA8CodexHandoff only affects the A8 launcher. Reuse the engine timer:
// it disarms for follow-ups and never closes an outstanding approval.
func (e *Engine) SetA8CodexHandoff(enabled bool) {
	if e.agent.Name() != "codex" {
		return
	}
	if enabled {
		e.SetAgentSessionIdleTimeout(5 * time.Second)
	} else {
		e.SetAgentSessionIdleTimeout(0)
	}
}

// DSH and Codex persist their own context. Never recycle unrelated ACP agents.
func a8HandoffAgent(agent Agent) bool {
	return a8RequiresResume(agent) && (agent.Name() == "codex" || a8ProfileKey(agent) == "dsh")
}

// EnableA8DSHHandoff releases the Harness writer after the completed turn.
// Session ID and history stay in the existing bridge store.
func (e *Engine) EnableA8DSHHandoff() {
	if a8HandoffAgent(e.agent) && a8ProfileKey(e.agent) == "dsh" {
		e.SetAgentSessionIdleTimeout(5 * time.Second)
	}
}
