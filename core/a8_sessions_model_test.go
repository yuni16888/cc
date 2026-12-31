package core

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestA8SessionModelRestoredAndChecked(t *testing.T) {
	const key = "test:owner"
	const label = "项目"
	p := &a8SessionPlatform{}
	p.n = "test"
	models := []ModelOption{{Name: "relay/a"}, {Name: "relay/b"}}
	path := filepath.Join(t.TempDir(), "sessions.json")
	prev := a8Targets
	defer func() { a8Targets = prev }()
	var e *Engine
	var agent *stubStrictModelAgent
	start := func() {
		agent = &stubStrictModelAgent{models: models}
		agent.SetModel(models[0].Name)
		agent.SetProviders([]ProviderConfig{{Name: "a8", Models: models}})
		agent.SetActiveProvider("a8")
		e = NewEngine(label, agent, []Platform{p}, path, LangChinese)
		t.Cleanup(e.cancel)
		a8Targets = []A8Profile{{Label: label, Agent: agent.Name()}}
	}
	start()
	send := func(input string) {
		t.Helper()
		if !e.a8Menu(p, &Message{SessionKey: key, Platform: "test", UserID: "owner", Content: input, ReplyCtx: "ctx"}) {
			t.Fatalf("unhandled %s", input)
		}
	}
	tap := func(label string) {
		t.Helper()
		for _, r := range p.buttonRows {
			for _, b := range r {
				if strings.Contains(b.Text, label) {
					send(strings.TrimPrefix(b.Data, "cmd:"))
					return
				}
			}
		}
		t.Fatalf("missing %q in %v", label, p.buttonRows)
	}
	send("/new 第一项")
	s := e.sessions.GetOrCreateActive(key)
	s.SetAgentSessionID("real-id", agent.Name())
	s.AddHistory("user", "之前的问题")
	send("🧠切换模型")
	tap("relay/b")
	if s.A8.Model != "relay/b" || agent.GetActiveProvider().Model != "relay/b" {
		t.Fatal("model not recorded")
	}
	send("💬新建聊天")
	if agent.GetModel() != "relay/a" || agent.GetActiveProvider().Model != "relay/a" {
		t.Fatal("new session inherited previous model")
	}
	send("📂会话列表")
	tap("第一项")
	if !strings.Contains(p.buttonContent, "会话曾选模型  relay/b") {
		t.Fatal(p.buttonContent)
	}
	tap("切换会话")
	if agent.GetActiveProvider().Model != "relay/b" || e.sessions.GetOrCreateActive(key) != s || s.HistoryLen() != 1 || s.GetAgentSessionID() != "real-id" {
		t.Fatal("model restoration damaged session")
	}
	start()
	send("🏠返回首页")
	if agent.GetModel() != "relay/b" {
		t.Fatal("selection lost after restart")
	}
	start()
	e.platforms = append(e.platforms, &stubPlatformEngine{n: "other"})
	send("🏠返回首页")
	if agent.GetModel() != "relay/a" {
		t.Fatal("automatic model restore escaped into multi-platform engine")
	}
	models = models[:1]
	start()
	send("🏠返回首页")
	if agent.GetModel() != "relay/a" || !strings.Contains(strings.Join(p.getSent(), ""), "不在配置") {
		t.Fatal("removed model silently restored")
	}
}
