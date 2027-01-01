package core

import (
	"context"
	"sync"
	"testing"
	"time"
)

type a8HandoffRaceAgent struct{ controllableAgent }

func (*a8HandoffRaceAgent) Name() string          { return "codex" }
func (*a8HandoffRaceAgent) A8RequireResume() bool { return true }

// A follow-up wins interactiveMu. A queued timer must already be obsolete
// when getOrCreate returns, before the caller starts typing or sending.
func TestA8HandoffClaimsLiveSession(t *testing.T) {
	const key = "telegram:1:1"
	p := &stubPlatformEngine{n: "telegram"}
	a := &a8HandoffRaceAgent{}
	e := NewEngine("test", a, []Platform{p}, "", LangChinese)
	defer func() { _ = e.Stop() }()
	s := e.sessions.GetOrCreateActive(key)
	s.SetAgentSessionID("native", a.Name())
	live := newControllableSession("native")
	timer, cancel := context.WithCancel(context.Background())
	defer cancel()
	st := &interactiveState{agent: a, agentSession: live, agentSessionIdleToken: 7, agentSessionIdleCancel: cancel}
	e.interactiveStates[key] = st
	got := e.getOrCreateInteractiveStateWith(key, p, "ctx", s, e.sessions, nil, "")
	if got != st || timer.Err() == nil {
		t.Fatal("live session was not claimed before returning")
	}
	e.cleanupInteractiveStateForIdleToken(key, st, 7, time.Second)
	if !live.Alive() || st.agentSession != live {
		t.Fatal("expired timer detached a reused process")
	}
	// A late unsolicited event may re-arm a new timer after the claim.
	gen, ok := s.TryLock()
	if !ok {
		t.Fatal("could not start turn")
	}
	defer s.Unlock(gen)
	st.agentSessionIdleToken = 8
	e.cleanupInteractiveStateForIdleToken(key, st, 8, time.Second)
	if !live.Alive() || st.agentSession != live {
		t.Fatal("new timer detached an active turn")
	}
}

// The timer wins interactiveMu. Freeze teardown at its earliest externally
// observable point (reader cancellation) and check that no replacement runs
// until the old process has actually finished closing.
func TestA8HandoffRegistersBeforeDetach(t *testing.T) {
	const key = "telegram:1:1"
	p := &stubPlatformEngine{n: "telegram"}
	a := &a8HandoffRaceAgent{}
	old := newControllableSession("native")
	next := newControllableSession("native")
	started := make(chan bool, 1)
	a.startSessionFn = func(_ context.Context, id string) (AgentSession, error) {
		started <- old.closeFinished.Load() && id == "native"
		return next, nil
	}
	e := NewEngine("test", a, []Platform{p}, "", LangChinese)
	defer func() { _ = e.Stop() }()
	s := e.sessions.GetOrCreateActive(key)
	s.SetAgentSessionID("native", a.Name())
	detached, release := make(chan struct{}), make(chan struct{})
	unblock := sync.OnceFunc(func() { close(release) })
	defer unblock()
	st := &interactiveState{agent: a, agentSession: old, busySession: s, agentSessionIdleToken: 7, unsolicitedCancel: func() { close(detached); <-release }}
	e.interactiveStates[key] = st
	done := make(chan struct{})
	go func() { defer close(done); e.cleanupInteractiveStateForIdleToken(key, st, 7, time.Second) }()
	select {
	case <-detached:
	case <-time.After(2 * time.Second):
		t.Fatal("idle close did not enter reader shutdown")
	}
	e.closingMu.Lock()
	registered := e.closingSessions[key] != nil
	e.closingMu.Unlock()
	if !registered {
		t.Error("old process is detached but its close is not registered")
	}
	resumed := make(chan *interactiveState, 1)
	go func() { resumed <- e.getOrCreateInteractiveStateWith(key, p, "ctx", s, e.sessions, nil, "") }()
	unblock()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("teardown blocked by resume")
	}
	select {
	case got := <-resumed:
		if got.agentSession != next || !<-started {
			t.Fatal("replacement started too soon or lost the native ID")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("resume did not wake after close")
	}
}
