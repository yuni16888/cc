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
