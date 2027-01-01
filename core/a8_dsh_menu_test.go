package core

import (
	"context"
	"strings"
	"testing"
)

type a8DSMenuAgent struct {
	a8MirrorStub
}

func (*a8DSMenuAgent) Name() string          { return "acp" }
func (*a8DSMenuAgent) A8ProfileID() string   { return "dsh" }
func (*a8DSMenuAgent) A8RequireResume() bool { return true }
func (*a8DSMenuAgent) A8DSHLabel(id string) string {
	if id == "native-one" {
		return "DS 标题"
	}
	return "api_key=do-not-display"
}
func (a *a8DSMenuAgent) A8DSHSnapshot(ctx context.Context, id string) ([]HistoryEntry, string, error) {
	return a.A8CodexSnapshot(ctx, id)
}
func TestA8DSHEchoPrivateSwitch(t *testing.T) {
	f := pairedA8(t)
	a := &a8DSMenuAgent{}
	f.agent = a
	f.s.SetAgentSessionID("native-one", "acp")
	f.send("/a8s list", true)
	detail := f.button("当前会话")
	f.send(detail, false)
	if a.reads.Load() != 0 {
		t.Fatal("unverified callback exposed DS")
	}
	f.send(detail, true)
	if !strings.Contains(f.buttonContent, "DS 最近对话") || !strings.Contains(f.buttonContent, "手机消息") {
		t.Fatal(f.buttonContent)
	}
	f.tap("同步电脑")
	f.tap("开启同步")
	f.wait(t, "DS · 同一会话")
	f.send("/new", false)
	f.a8Mirror.Lock()
	active := f.a8Mirror.cancel != nil
	f.a8Mirror.Unlock()
	if active {
		t.Fatal("mirror survived a switch")
	}
}
func TestA8DSHStaleSelection(t *testing.T) {
	f := pairedA8(t)
	a := &a8DSMenuAgent{}
	msg := f.msg
	msg.MessageID = "cb:1"
	msg.ReplyCtx = true
	m := a8SessionMenu{Engine: f.Engine, p: f.a8Paired, msg: &msg, agent: a, sm: f.sessions, active: f.s, user: msg.SessionKey, interactiveKey: msg.SessionKey}
	if m.dsLabel(AgentSessionInfo{ID: "other", Summary: "safe"}) != "safe" || !strings.Contains(m.dsLabel(AgentSessionInfo{ID: "native-one"}), "DS 标题") {
		t.Fatal("label filter")
	}
	b := f.sessions.NewSession(m.user, "B")
	m.activate(nil, &AgentSessionInfo{ID: "native-one"}, "")
	if f.sessions.ActiveSessionID(m.user) != b.ID {
		t.Fatal("stale selection displaced B")
	}
}
