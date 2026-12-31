package core

import "testing"

func TestA8IndependentPlatforms(t *testing.T) {
	e := newTestEngine()
	a, b := &stubPlatformEngine{n: "first"}, &stubPlatformEngine{n: "second"}
	e.SetPlatformAccess(a, "alice", "model")
	e.SetPlatformAccess(b, "bob", "history")
	for _, p := range []Platform{a, b} {
		for _, user := range []string{"alice", "bob", ""} {
			e.ReceiveMessage(p, &Message{Platform: p.Name(), UserID: user, SessionKey: p.Name() + ":" + user, Content: "/version"})
		}
	}
	if len(a.getSent()) != 1 || len(b.getSent()) != 1 {
		t.Fatalf("unauthorized reply count %v %v", a.getSent(), b.getSent())
	}
	if e.platformAllows(a, "alice", "model") || !e.platformAllows(b, "bob", "model") || e.platformAllows(b, "alice", "history") {
		t.Fatal("command scope")
	}
	if e.platformCard(a, "nav:/history", "first:alice", "bob") != nil {
		t.Fatal("foreign actor accepted")
	}
}
