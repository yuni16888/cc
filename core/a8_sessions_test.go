package core

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
)

type a8SessionPlatform struct {
	stubInlineButtonPlatform
	exported FileAttachment
}

func (*a8SessionPlatform) A8Enabled() bool { return true }
func (p *a8SessionPlatform) SendFile(_ context.Context, _ any, f FileAttachment) error {
	p.exported = f
	return nil
}

func TestA8SessionJourney(t *testing.T) {
	p := &a8SessionPlatform{}
	p.n = "test"
	path := filepath.Join(t.TempDir(), "sessions.json")
	e := NewEngine("项目甲", &switchHistoryAgent{}, []Platform{p}, path, LangChinese)
	defer e.cancel()
	user := "test:31"
	send := func(input string) {
		t.Helper()
		e.ReceiveMessage(p, &Message{SessionKey: user, Platform: "test", UserID: "31", Content: input, ReplyCtx: "ctx"})
		for _, r := range p.buttonRows {
			for _, b := range r {
				if len(b.Data) > 64 {
					t.Fatal(b)
				}
			}
		}
	}
	find := func(label string) string {
		t.Helper()
		for _, r := range p.buttonRows {
			for _, b := range r {
				if strings.Contains(b.Text, label) {
					return strings.TrimPrefix(b.Data, "cmd:")
				}
			}
		}
		t.Fatalf("button %q absent: %s %v %v", label, p.buttonContent, p.buttonRows, p.getSent())
		return ""
	}
	tap := func(label string) { t.Helper(); send(find(label)) }
	send("📂会话列表")
	tap("电脑历史")
	tap("previous chat")
	s := e.sessions.GetOrCreateActive(user)
	if s.GetAgentSessionID() != "gemini-session" || !strings.Contains(p.buttonContent, "old answer") {
		t.Fatalf("restore failed: %s", p.buttonContent)
	}
	s.SetActiveProvider("provider-a")
	tap("收藏")
	tap("置顶")
	tap("重命名")
	send("进度跟踪")
	tap("编辑备忘")
	send("决策记录")
	send("📜历史记录")
	tap("搜索")
	send("old prompt")
	if strings.Contains(p.buttonContent, "old answer") || !strings.Contains(p.buttonContent, "old prompt") {
		t.Fatal(p.buttonContent)
	}
	tap("全部")
	tap("导出 MD")
	if !strings.Contains(string(p.exported.Data), "## 助手") || !strings.HasSuffix(p.exported.FileName, ".md") {
		t.Fatal(p.exported)
	}
	s.AddHistory("user", strings.Repeat("开", 2200)+"完毕")
	send("📜历史记录")
	tap("下一页")
	if !strings.Contains(p.buttonContent, "完毕") {
		t.Fatal(p.buttonContent)
	}
	gen, _ := s.TryLock()
	send("💬新建聊天")
	if s != e.sessions.GetOrCreateActive(user) {
		t.Fatal("switched during busy turn")
	}
	s.Unlock(gen)
	send("💬新建聊天")
	if s == e.sessions.GetOrCreateActive(user) {
		t.Fatal("new session absent")
	}
	reload := NewSessionManager(path).FindByID(s.ID)
	if reload == nil || reload.GetAgentSessionID() != "gemini-session" || reload.GetActiveProvider() != "provider-a" || !reload.A8.Pin || !reload.A8.Favorite || reload.A8.Note != "决策记录" || reload.HistoryLen() != 3 {
		t.Fatalf("lost metadata or history: %+v", reload)
	}
	send("📂会话列表")
	tap("搜索")
	send("跟踪")
	stale := find("进度跟踪")
	user = "test:22"
	send(stale)
	if !strings.Contains(p.buttonContent, "过期") {
		t.Fatal("foreign callback accepted")
	}
	user = "test:31"
	send(stale)
	tap("归档")
	tap("会话列表")
	tap("归档")
	tap("进度跟踪")
	tap("移出归档")
	tap("切换会话")
	if s != e.sessions.GetOrCreateActive(user) {
		t.Fatal("wrong session")
	}
	send("/new")
	send(stale)
	tap("删除")
	confirm := find("确认删除")
	tap("取消")
	send(confirm)
	if e.sessions.FindByID(s.ID) == nil {
		t.Fatal("stale confirmation deleted session")
	}
	send(stale)
	tap("删除")
	tap("确认删除")
	if e.sessions.FindByID(s.ID) != nil {
		t.Fatal("local record retained")
	}
}

func TestA8SessionWindowBounds(t *testing.T) {
	for _, raw := range []string{"-1", "0", "10000000000000000000", "3", "4", "text"} {
		lo, hi, _, _ := a8Window(raw, 7, 3, "page %d")
		if lo < 0 || lo >= hi || hi > 7 {
			t.Fail()
		}
	}
}
