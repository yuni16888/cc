package core

import "strings"

// Optional additional restrictions for launcher-managed platforms. Ordinary
// configurations continue to use their native adapter and role checks.
type platformPolicy struct{ users, disabled map[string]bool }

func (e *Engine) SetPlatformAccess(p Platform, allowed, disabled string) {
	if e.platformAccess == nil {
		e.platformAccess = make(map[Platform]platformPolicy)
	}
	policy := platformPolicy{users: map[string]bool{}, disabled: map[string]bool{}}
	for _, raw := range strings.Split(allowed, ",") {
		if id := strings.TrimSpace(raw); id != "" && id != "*" {
			policy.users[id] = true
		}
	}
	for _, raw := range strings.Split(disabled, ",") {
		name := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "/")
		if name == "" {
			continue
		}
		if id := matchPrefix(name, builtinCommands); id != "" {
			name = id
		}
		policy.disabled[name] = true
	}
	e.platformAccess[p] = policy
}
func (e *Engine) platformAllows(p Platform, user, command string) bool {
	if e.platformAccess == nil {
		return true
	}
	pol, ok := e.platformAccess[p]
	return !ok || (pol.users[user] && (command == "" || (!pol.disabled["*"] && !pol.disabled[command])))
}
func (e *Engine) platformCard(p Platform, action, key, user string) *Card {
	_, raw, _ := strings.Cut(action, ":")
	cmd, _, _ := strings.Cut(raw, " ")
	if !e.platformAllows(p, user, cardActionCommandID(cmd)) {
		return nil
	}
	return e.handleCardNavForUser(action, key, user)
}
