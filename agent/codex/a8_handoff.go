package codex

// A locked thread is not permission to silently start a new conversation.
func (a *Agent) A8RequireResume() bool { return a.readOnlyCatalog }
