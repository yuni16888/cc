package core

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

type a8MenuTestPlatform struct{ stubInlineButtonPlatform }

func (*a8MenuTestPlatform) A8Enabled() bool { return true }
func TestA8MenuModelNavigation(t *testing.T) {
	p := &a8MenuTestPlatform{}
	p.n = "test"
	a := &stubStrictModelAgent{}
	for i := 0; i < 8; i++ {
		a.models = append(a.models, ModelOption{Name: fmt.Sprintf("company/test-%d", i)})
	}
	a.models[7].Alias = "深度"
	e := NewEngine("示例项目", a, []Platform{p}, filepath.Join(t.TempDir(), "sessions.json"), LangChinese)
	defer e.cancel()
	send := func(input string) {
		t.Helper()
		e.ReceiveMessage(p, &Message{SessionKey: "test:7:7", Platform: "test", UserID: "7", Content: input})
		for _, row := range p.buttonRows {
			for _, b := range row {
				if len(b.Data) > 64 {
					t.Errorf("oversized %q", b.Data)
				}
			}
		}
	}
	tap := func(label string) {
		t.Helper()
		for _, row := range p.buttonRows {
			for _, b := range row {
				if strings.Contains(b.Text, label) {
					send(strings.TrimPrefix(b.Data, "cmd:"))
					return
				}
			}
		}
		t.Fatalf("missing %q in %+v", label, p.buttonRows)
	}
	send("/start")
	if sent := p.getSent(); len(sent) != 1 || !strings.Contains(sent[0], "示例项目") {
		t.Fatalf("home %v", sent)
	}
	send("🧠切换模型")
	tap("下一页")
	tap("搜索")
	send("深度")
	if !strings.Contains(p.buttonContent, "共 1 个") {
		t.Fatal(p.buttonContent)
	}
	tap("☆")
	tap("收藏")
	a.models[7], a.models[0] = a.models[0], a.models[7]
	tap("深度")
	if a.GetModel() != "company/test-7" {
		t.Fatal(a.GetModel())
	}
	send("🧠切换模型")
	tap("最近")
	if !strings.Contains(p.buttonContent, "共 1 个") {
		t.Fatal(p.buttonContent)
	}
	tap("搜索")
	send("🏠返回首页")
	s := e.sessions.GetOrCreateActive("test:7:7")
	s.SetAgentSessionID("original", "stub")
	s.AddHistory("user", "必须保留")
	send("⚙️系统设置")
	tap("推理强度")
	tap("high")
	if a.GetReasoningEffort() != "high" || s.GetAgentSessionID() != "original" || s.HistoryLen() != 1 {
		t.Fatal("effort switch lost session")
	}
	if e.a8Menu(p, &Message{SessionKey: "test:7:7", Content: "普通任务"}) {
		t.Fatal("ordinary message intercepted")
	}
	if e.a8Menu(&stubPlatformEngine{}, &Message{Content: "🧠切换模型"}) {
		t.Fatal("unexpected activation")
	}
}
