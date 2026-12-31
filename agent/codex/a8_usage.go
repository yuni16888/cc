package codex

import "github.com/chenhg5/cc-connect/core"

// Managed under appServerSession.stateMu. A fresh thread has a known zero
// baseline; a resumed thread has no baseline until its first observed result.
// A "last" snapshot is never used by itself as a measure of the turn.
type a8TurnUsage struct {
	baseline, latest codexTokenUsage
	known, seen, gap bool
	turn             string
}

func (u *a8TurnUsage) begin(id string) {
	if u.turn == id {
		return
	}
	if u.turn != "" {
		*u = a8TurnUsage{}
	}
	u.turn = id
}

func validA8Counts(t codexTokenUsage) bool {
	return t.TotalTokens > 0 && t.InputTokens >= 0 && t.OutputTokens >= 0 &&
		t.CachedInputTokens >= 0 && t.CachedInputTokens <= t.InputTokens &&
		t.ReasoningOutputTokens >= 0 && t.ReasoningOutputTokens <= t.OutputTokens &&
		t.InputTokens == t.TotalTokens-t.OutputTokens
}

func (u *a8TurnUsage) observe(n appServerThreadTokenUsageNotification) {
	if u.turn == "" || n.TurnID != u.turn {
		return
	}
	total, last := n.TokenUsage.Total, n.TokenUsage.Last
	if !validA8Counts(total) {
		u.gap = true
		u.seen = false
		return
	}
	prev := u.baseline
	if u.seen {
		prev = u.latest
	}
	// Repeated usage snapshots (e.g. limit notifications) add no usage.
	if total == prev {
		return
	}
	// Missing notifications, resets and stale baselines must never produce an
	// inflated per-turn delta. The current total can seed the next turn.
	if !validA8Counts(last) || last.InputTokens != total.InputTokens-prev.InputTokens ||
		last.OutputTokens != total.OutputTokens-prev.OutputTokens ||
		last.CachedInputTokens != total.CachedInputTokens-prev.CachedInputTokens {
		u.gap = true
	}
	u.latest = total
	u.seen = true
}

func (u *a8TurnUsage) finish(id string, ev *core.Event) {
	if u.turn == id && u.seen && u.known && !u.gap {
		cached := u.latest.CachedInputTokens - u.baseline.CachedInputTokens
		ev.InputTokens = u.latest.InputTokens - u.baseline.InputTokens - cached
		ev.CacheReadInputTokens = cached
		ev.OutputTokens = u.latest.OutputTokens - u.baseline.OutputTokens
	}
	*u = a8TurnUsage{baseline: u.latest, known: u.seen && u.turn == id}
}
