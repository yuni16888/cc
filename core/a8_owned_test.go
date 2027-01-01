package core

import "testing"

func TestA8SessionMenuPrivacy(t *testing.T) {
	e := NewEngine("test", &a8HandoffRaceAgent{}, []Platform{&stubPlatformEngine{n: "telegram"}, &stubPlatformEngine{n: "feishu"}}, "", LangChinese)
	defer func() { _ = e.Stop() }()
	const key = "telegram:1:1"
	sm := e.sessions
	sm.GetOrCreateActive(key).SetAgentSessionID("mine", "codex")
	sm.GetOrCreateActive("feishu:other").SetAgentSessionID("other", "codex")
	sm.GetOrCreateActive("telegram:2:2").SetAgentSessionID("old", "codex")
	all := []AgentSessionInfo{{ID: "mine"}, {ID: "other"}, {ID: "old"}, {ID: "desktop"}}
	if got := e.applySessionFilter(all, sm, key); len(got) != 4 {
		t.Fatal("changed upstream behavior", got)
	}
	e.EnableA8SessionPrivacy()
	for owner, id := range map[string]string{key: "mine", "feishu:other": "other", "telegram:2:2": "old"} {
		if got := e.applySessionFilter(all, sm, owner); len(got) != 2 || got[0].ID != id || got[1].ID != "desktop" {
			t.Fatal("unexpected session visibility", owner, got)
		}
	}
}
