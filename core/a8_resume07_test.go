package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

type a8ResumeAgent struct {
	stubStartSessionAgent
	strict, valid bool
}

func (a *a8ResumeAgent) A8RequireResume() bool                          { return a.strict }
func (a *a8ResumeAgent) ValidateSessionID(context.Context, string) bool { return a.valid }

func TestA8ResumeFailurePreservesBinding(t *testing.T) {
	for _, tc := range []struct {
		name  string
		valid bool
		want  []string
	}{
		{"unverified", false, nil},
		{"unavailable", true, []string{"original"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &a8ResumeAgent{strict: true, valid: tc.valid}
			a.failIDs = map[string]error{"original": errors.New("private details")}
			p := &stubPlatformEngine{n: "test"}
			e := NewEngine("test", a, []Platform{p}, "", LangChinese)
			defer e.Stop()
			const key = "test:user"
			session := e.sessions.GetOrCreateActive(key)
			session.SetAgentSessionID("original", a.Name())
			gen, ok := session.TryLock()
			if !ok {
				t.Fatal("busy")
			}
			e.processInteractiveMessage(p, &Message{SessionKey: key, ReplyCtx: "ctx", Content: "continue"}, session, gen)
			if !slices.Equal(a.calls, tc.want) || session.GetAgentSessionID() != "original" || session.Busy() {
				t.Fatalf("calls=%v id=%q busy=%v", a.calls, session.GetAgentSessionID(), session.Busy())
			}
			got := strings.Join(p.getSent(), " ")
			if !strings.Contains(got, "未发送给助手") || strings.Contains(got, "private details") {
				t.Fatalf("notice %q", got)
			}
		})
	}
}

func TestA8ResumeFreshAndUnmanaged(t *testing.T) {
	for _, tc := range []struct {
		name, id      string
		strict, valid bool
		want          []string
	}{
		{"fresh", "", true, true, []string{""}},
		{"unmanaged-invalid", "original", false, false, []string{""}},
		{"unmanaged-failed", "original", false, true, []string{"original", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &a8ResumeAgent{strict: tc.strict, valid: tc.valid}
			a.failIDs = map[string]error{"original": errors.New("failed")}
			p := &stubPlatformEngine{n: "test"}
			e := NewEngine("test", a, []Platform{p}, "", LangChinese)
			defer e.Stop()
			const key = "test:user"
			session := e.sessions.GetOrCreateActive(key)
			session.SetAgentSessionID(tc.id, a.Name())
			st := e.getOrCreateInteractiveStateWith(key, p, "ctx", session, e.sessions, nil, "")
			if st.agentSession == nil || !slices.Equal(a.calls, tc.want) || st.a8ResumeBlocked {
				t.Fatalf("calls=%v blocked=%v", a.calls, st.a8ResumeBlocked)
			}
		})
	}
}
