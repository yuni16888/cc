package core

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

type a8Paired struct{ a8TestSender }

func (p *a8Paired) A8OwnerID() string                       { return "7" }
func (p *a8Paired) A8PrivateUpdate(reply any, cb bool) bool { return reply == cb }

type a8Capable struct{ stubStrictModelAgent }

func (*a8Capable) A8TurnOptionsSupported() bool { return true }

type a8Capture struct {
	*controllableAgentSession
	progress   bool
	mode, team string
	denied     int
}

func (s *a8Capture) SetA8Progress(on bool) { s.progress = on }
func (s *a8Capture) SetA8TurnOptions(mode, team string) error {
	if !s.progress {
		return fmt.Errorf("options before progress")
	}
	s.mode, s.team = mode, team
	return nil
}
func (s *a8Capture) RespondPermission(id string, r PermissionResult) error {
	if r.Behavior == "deny" {
		s.denied++
	}
	return nil
}

type a8AccessTest struct {
	*Engine
	*a8Paired
	s   *Session
	msg Message
	t   *testing.T
	n   int
}

func pairedA8(t *testing.T) *a8AccessTest {
	p := &a8Paired{}
	p.n = "test"
	p.frames = make(chan a8TaskFrame, 40)
	e := NewEngine("示例", &a8Capable{}, []Platform{p}, "", LangChinese)
	t.Cleanup(e.cancel)
	e.SetA8Access("7", true)
	msg := Message{SessionKey: "test:7:7", Platform: "test", UserID: "7", ReplyCtx: false}
	s := e.sessions.GetOrCreateActive(msg.SessionKey)
	return &a8AccessTest{Engine: e, a8Paired: p, s: s, msg: msg, t: t}
}
func (f *a8AccessTest) send(text string, cb bool) {
	f.t.Helper()
	msg := f.msg
	msg.Content = text
	msg.ReplyCtx = cb
	f.n++
	if cb {
		msg.MessageID = fmt.Sprintf("cb:%d", f.n)
	}
	f.ReceiveMessage(f.a8Paired, &msg)
	for _, row := range f.buttonRows {
		for _, b := range row {
			if len(b.Data) > 64 {
				f.t.Fatalf("callback length %d", len(b.Data))
			}
		}
	}
}
func (f *a8AccessTest) button(label string) string {
	f.t.Helper()
	for _, row := range f.buttonRows {
		for _, b := range row {
			if strings.TrimPrefix(b.Text, "✓ ") == label {
				return strings.TrimPrefix(b.Data, "cmd:")
			}
		}
	}
	f.t.Fatalf("missing button %s in %v: %s", label, f.buttonRows, f.buttonContent)
	return ""
}
func (f *a8AccessTest) tap(label string) { f.t.Helper(); f.send(f.button(label), true) }
func (f *a8AccessTest) choose(mode, scope string) {
	f.t.Helper()
	f.send("🔐 权限", false)
	f.tap(mode)
	f.tap(scope)
	f.tap("确认启用")
	if !strings.Contains(f.buttonContent, "已选择") {
		f.t.Fatal(f.buttonContent)
	}
}
func (f *a8AccessTest) reserve() a8TurnTicket { return f.a8Reserve(f.a8Paired, &f.msg, f.s) }
func TestA8AccessKeyboardAndTurn(t *testing.T) {
	f := pairedA8(t)
	if !reflect.DeepEqual(A8Keyboard(), [][]string{{"💬 新建", "📂 会话", "🧠 模型"}, {"🔐 权限", "📋 任务", "••• 更多"}}) {
		t.Fatal(A8Keyboard())
	}
	f.send("••• 更多", false)
	for _, b := range []string{"历史记录", "切换助手", "项目管理", "用量统计", "协作方式", "显示设置"} {
		f.button(b)
	}
	f.tap("协作方式")
	f.tap("请求并行")
	f.choose("项目自动", "仅下个任务")
	ticket := f.reserve()
	f.s.SetAgentSessionID("first", f.agent.Name())
	as := &a8Capture{controllableAgentSession: newControllableSession("first")}
	st := &interactiveState{}
	if err := f.a8ActivateTurn(as, f.a8Paired, f.s, ticket, st); err != nil || as.mode != "full-auto" || as.team != "parallel" {
		t.Fatal(err, as.mode, as.team)
	}
	q := queuedMessage{platform: f.a8Paired, msgSessionKey: f.msg.SessionKey, msgPlatform: "test", userID: "7", replyCtx: false}
	if next := f.a8QueuedTicket(q, f.s); next.choice.mode != "suggest" || next.choice.team != "parallel" {
		t.Fatal(next)
	}
	f.choose("完全访问", "当前会话")
	for i := 0; i < 2; i++ {
		if err := f.a8ActivateTurn(as, f.a8Paired, f.s, f.reserve(), st); err != nil || as.mode != "yolo" {
			t.Fatal(err, as.mode)
		}
	}
	f.tap("恢复默认")
	if !strings.Contains(f.buttonContent, "已失效") {
		t.Fatal("accepted stale control after turn")
	}
	f.send("🔐 权限", false)
	f.tap("恢复默认")
	if ticket := f.reserve(); ticket.choice.mode != "suggest" {
		t.Fatal(ticket)
	}
	f.choose("项目自动", "仅下个任务")
	_ = f.reserve() // Startup fails, no Send.
	if ticket := f.reserve(); ticket.choice.mode != "suggest" {
		t.Fatal(ticket)
	}
}
func TestA8AccessConfirmIsBoundAndExpires(t *testing.T) {
	f := pairedA8(t)
	f.SetA8Access("7", false)
	f.send("🔐 权限", false)
	f.tap("完全访问")
	if !strings.Contains(f.buttonContent, "等待本机确认") || f.a8Access.choice.mode != "" {
		t.Fatal(f.buttonContent)
	}
	f.send("🔐 权限", false)
	f.tap("项目自动")
	f.tap("当前会话")
	confirm := f.button("确认启用")
	f.send(confirm, false) // Pasted text
	if f.a8Access.choice.mode != "" {
		t.Fatal("accepted text")
	}
	f.a8Access.pending.expires = time.Now().Add(-time.Minute)
	f.send(confirm, true)
	if !strings.Contains(f.buttonContent, "已失效") || f.a8Access.choice.mode != "" {
		t.Fatal(f.buttonContent)
	}
	f.send("🔐 权限", false)
	f.tap("项目自动")
	f.tap("当前会话")
	confirm = f.button("确认启用")
	f.send(confirm, true)
	rev := f.a8Access.revision
	f.send(confirm, true)
	if f.a8Access.revision != rev || !strings.Contains(f.buttonContent, "已失效") {
		t.Fatal("replayed")
	}
	f.s.SetAgentSessionID("prior", f.agent.Name())
	f.choose("项目自动", "当前会话")
	ticket := f.reserve()
	f.s.SetAgentSessionID("replacement", f.agent.Name())
	as := &a8Capture{controllableAgentSession: newControllableSession("replacement")}
	if err := f.a8ActivateTurn(as, f.a8Paired, f.s, ticket, &interactiveState{}); err == nil || as.mode != "" {
		t.Fatal("accepted changed thread")
	}
	if f.reserve().choice.mode != "suggest" {
		t.Fatal("grant persisted")
	}
}
func TestA8AccessSourceAndRevocation(t *testing.T) {
	for _, test := range []struct {
		name   string
		change func(*a8AccessTest)
	}{
		{"owner", func(f *a8AccessTest) { f.msg.UserID = "8" }},
		{"local", func(f *a8AccessTest) { f.SetA8Access("", true) }},
		{"reconfigure", func(f *a8AccessTest) { f.SetA8Access("7", true) }},
		{"group", func(f *a8AccessTest) { f.msg.SessionKey = "test:-234:7" }},
		{"relay", func(f *a8AccessTest) { f.msg.ReplyCtx = nil }},
		{"cron", func(f *a8AccessTest) { f.msg.DeliveryLabel = "cron" }},
		{"multi", func(f *a8AccessTest) { f.platforms = append(f.platforms, &stubPlatformEngine{}) }},
		{"workspace", func(f *a8AccessTest) { f.multiWorkspace = true }},
		{"new", func(f *a8AccessTest) {
			f.send("💬 新建", false)
			f.s = f.sessions.GetOrCreateActive(f.msg.SessionKey)
		}},
		{"busy", func(f *a8AccessTest) {
			f.s.TryLock()
			f.send("🔐 权限", false)
			if !strings.Contains(f.buttonContent, "任务尚未结束") {
				f.t.Fatal(f.buttonContent)
			}
			f.a8Revoke(f.msg.SessionKey)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := pairedA8(t)
			f.choose("完全访问", "当前会话")
			test.change(f)
			if v := f.reserve(); v.choice.mode == "yolo" {
				t.Fatal(v)
			}
		})
	}
}
func TestA8AccessChildActivity(t *testing.T) {
	task := &a8Task{start: time.Now(), phase: a8Running, choice: a8Choice{mode: "full-auto", scope: "once", team: "parallel"}}
	task.record(Event{Type: EventToolUse, ToolName: "child"})
	_, rows := task.renderLocked(time.Now())
	if len(rows[0]) != 2 {
		t.Fatal("invented collaboration")
	}
	task.record(Event{Type: EventA8Progress, Content: "子助手 · 编译完成"})
	task.record(Event{Type: EventToolResult, ToolResult: "other work"})
	text, rows := task.renderLocked(time.Now())
	if !strings.Contains(text, "编译完成") || rows[0][1].Text != "查看分工" {
		t.Fatal(text, rows)
	}
	task.expanded, task.childrenOnly = true, true
	text, _ = task.renderLocked(time.Now())
	if !strings.Contains(text, "编译完成") || strings.Contains(text, "other work") {
		t.Fatal(text)
	}
	task.finish(a8Done)
	text, _ = task.renderLocked(time.Now())
	if strings.Contains(text, "编译完成") || !strings.Contains(text, "单次授权已用完") {
		t.Fatal(text)
	}
}
func TestA8AccessToolApproval(t *testing.T) {
	f := pairedA8(t)
	task := &a8Task{sender: f.a8Paired, key: f.msg.SessionKey, session: f.s.ID}
	as := &a8Capture{controllableAgentSession: newControllableSession("thread")}
	pend := &pendingPermission{a8Task: task, a8Code: "once", a8Thread: "thread", a8Expiry: time.Now().Add(time.Second), Resolved: make(chan struct{})}
	st := &interactiveState{pending: pend, agentSession: as, a8Current: task}
	if f.a8CheckPrompt(f.a8Paired, &f.msg, st, pend) {
		t.Fatal("allowed ordinary message")
	}
	f.msg.MessageID = "cb:123"
	f.msg.ReplyCtx = true
	if !f.a8CheckPrompt(f.a8Paired, &f.msg, st, pend) {
		t.Fatal("rejected valid callback")
	}
	pend.a8Thread = "other"
	if f.a8CheckPrompt(f.a8Paired, &f.msg, st, pend) {
		t.Fatal("wrong thread")
	}
	pend.a8Expiry = time.Now().Add(-time.Second)
	f.a8AwaitPrompt(st, pend)
	if st.pending != nil || as.denied != 1 {
		t.Fatal("not denied")
	}
}

// Drive the original foreground Send path, including the first native thread
// assignment and a second turn on the same live process.
type a8LaunchAgent struct {
	a8Capable
	runner *a8Runner
}

func (a *a8LaunchAgent) StartSession(context.Context, string) (AgentSession, error) {
	return a.runner, nil
}

type a8Runner struct {
	*a8Capture
	sent chan string
}

func (s *a8Runner) Send(_ string, _ string, _ []ImageAttachment, _ []FileAttachment) error {
	s.sent <- s.mode + " " + s.team
	s.events <- Event{Type: EventResult, Content: "完成", Done: true}
	return nil
}
func TestA8AccessNativeSend(t *testing.T) {
	f := pairedA8(t)
	runner := &a8Runner{a8Capture: &a8Capture{controllableAgentSession: newControllableSession("native-id")}, sent: make(chan string, 2)}
	f.agent = &a8LaunchAgent{runner: runner}
	f.choose("项目自动", "仅下个任务")
	for i, want := range []string{"full-auto auto", "suggest auto"} {
		msg := f.msg
		msg.Content = "本轮任务"
		msg.MessageID = fmt.Sprintf("task-%d", i)
		if i == 0 {
			msg.MessageID = "cb:brief"
			msg.ReplyCtx = true
		}
		gen, ok := f.s.TryLock()
		if !ok {
			t.Fatal("session busy")
		}
		done := make(chan struct{})
		go func() { defer close(done); f.processInteractiveMessage(f.a8Paired, &msg, f.s, gen) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatal("turn stuck")
		}
		select {
		case got := <-runner.sent:
			if got != want {
				t.Fatalf("got %q, want %q", got, want)
			}
		default:
			t.Fatalf("no Send: %v", f.getSent())
		}
	}
}
