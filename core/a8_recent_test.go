package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type recentAgent struct {
	stubAgent
	kind   string
	rows   []AgentSessionInfo
	err    error
	probes int
}

func (a *recentAgent) Name() string {
	if a.kind == "dsh" {
		return "acp"
	}
	return a.kind
}
func (a *recentAgent) A8ProfileID() string { return a.kind }
func (*recentAgent) A8RequireResume() bool { return true }
func (a *recentAgent) A8RecentSessions(context.Context) ([]AgentSessionInfo, error) {
	a.probes++
	return a.rows, a.err
}

type recentPlatform struct {
	a8Paired
	start func(context.Context) string
}

func (p *recentPlatform) SetA8Startup(fn func(context.Context) string) { p.start = fn }
func recentSetup(t *testing.T, kind string) (*Engine, *recentAgent, *recentPlatform) {
	t.Helper()
	p := &recentPlatform{}
	p.n = "telegram"
	a := &recentAgent{kind: kind}
	e := NewEngine("测试", a, []Platform{p}, filepath.Join(t.TempDir(), "store.json"), LangChinese)
	t.Cleanup(e.cancel)
	e.SetPlatformAccess(p, "7", "")
	e.EnableA8SessionPrivacy()
	return e, a, p
}
func TestA8RecentSelection(t *testing.T) {
	for _, kind := range []string{"codex", "dsh"} {
		t.Run(kind, func(t *testing.T) {
			e, a, p := recentSetup(t, kind)
			e.EnableA8Recent()
			key := "telegram:7:7"
			sm := e.sessions
			sm.SwitchToAgentSession("telegram:8:8", "other", a.Name(), "")
			arc := sm.SwitchToAgentSession(key, "archive", a.Name(), "")
			arc.A8.Archive = true
			wanted := sm.SwitchToAgentSession(key, "latest", a.Name(), "")
			sm.SwitchToAgentSession(key, "older", a.Name(), "")
			now := time.Now()
			a.rows = []AgentSessionInfo{
				{ID: "other", ModifiedAt: now}, {ID: "older", ModifiedAt: now.Add(-time.Hour)},
				{ID: "archive", ModifiedAt: now}, {ID: "latest", Summary: "private title", ModifiedAt: now.Add(-time.Minute)}}
			if p.start == nil {
				t.Fatal("no startup hook")
			}
			hint := p.start(e.ctx)
			if !strings.Contains(hint, "已选最近会话") || strings.Contains(hint, "private") || sm.ActiveSessionID(key) != wanted.ID || len(sm.ListSessions(key)) != 3 {
				t.Fatal(hint)
			}
			msg := Message{UserID: "7", Platform: "telegram", SessionKey: key, ReplyCtx: false, Content: "💬 新建"}
			if !e.a8Menu(p, &msg) || sm.GetOrCreateActive(key).GetAgentSessionID() != "" {
				t.Fatal("new failed")
			}
			msg.Content = "第一条消息"
			if e.a8Menu(p, &msg) || a.probes != 1 || sm.GetOrCreateActive(key).GetAgentSessionID() != "" {
				t.Fatal("new chat overridden")
			}
			msg.Content = "/a8s latest"
			e.a8Menu(p, &msg)
			if a.probes != 1 {
				t.Fatal("unverified callback")
			}
			msg.ReplyCtx = true
			msg.MessageID = "cb:1"
			e.a8Menu(p, &msg)
			if a.probes != 2 || sm.ActiveSessionID(key) != wanted.ID {
				t.Fatal("latest button")
			}
		})
	}
}
func TestA8RecentUncertain(t *testing.T) {
	e, a, p := recentSetup(t, "dsh")
	e.EnableA8Recent()
	key := "telegram:7:7"
	s := e.sessions.SwitchToAgentSession(key, "original", "acp", "")
	now := time.Now()
	check := func(ctx context.Context) {
		t.Helper()
		if hint := p.start(ctx); !strings.Contains(hint, "保留原选择") || e.sessions.ActiveSessionID(key) != s.ID {
			t.Fatal(hint)
		}
	}
	check(e.ctx)
	a.rows = []AgentSessionInfo{{ID: "A", ModifiedAt: now}, {ID: "B", ModifiedAt: now}}
	check(e.ctx)
	a.rows = a.rows[:1]
	a.err = errors.New("unavailable")
	check(e.ctx)
	a.err = nil
	ctx, cancel := context.WithCancel(e.ctx)
	cancel()
	check(ctx)
	g, _ := s.TryLock()
	check(e.ctx)
	s.UnlockWithoutUpdate(g)
	e.sessions.legacyData = true
	check(e.ctx)
}
func TestA8RecentPrivateOnly(t *testing.T) {
	for _, mode := range []string{"multi", "user", "standard", "assistant", "workspace"} {
		e, a, p := recentSetup(t, "codex")
		switch mode {
		case "multi":
			e.platforms = append(e.platforms, &stubPlatformEngine{})
		case "user":
			e.SetPlatformAccess(p, "8", "")
		case "standard":
			e.a8PrivateSessions = false
		case "assistant":
			a.kind = "claudecode"
		case "workspace":
			e.multiWorkspace = true
		}
		e.EnableA8Recent()
		if p.start != nil {
			t.Fatal(mode)
		}
	}
}

func TestA8RecentCorrupt(t *testing.T) {
	store := filepath.Join(t.TempDir(), "store.json")
	if err := os.WriteFile(store, []byte("bad record"), 0600); err != nil {
		t.Fatal(err)
	}
	e, a, p := recentSetup(t, "codex")
	e.sessions = NewSessionManager(store)
	e.EnableA8Recent()
	if hint := p.start(e.ctx); a.probes != 0 || !strings.Contains(hint, "暂停保存") {
		t.Fatal(hint)
	}
	e.sessions.GetOrCreateActive("telegram:7:7")
	e.sessions.Save()
	if b, err := os.ReadFile(store); err != nil || string(b) != "bad record" {
		t.Fatal("overwrote unreadable store")
	}
}
