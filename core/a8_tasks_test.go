package core

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
)

type a8TaskFrame struct {
	id      int
	text    string
	buttons [][]ButtonOption
}
type a8TestSender struct {
	stubInlineButtonPlatform
	frames chan a8TaskFrame
}

func (*a8TestSender) A8Enabled() bool { return true }
func (p *a8TestSender) A8TaskCard(ctx context.Context, _ any, id int, text string, b [][]ButtonOption) (int, error) {
	select {
	case p.frames <- a8TaskFrame{id, text, b}:
		return 32, nil
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}
func (p *a8TestSender) wait(t *testing.T, part string) a8TaskFrame {
	t.Helper()
	timer := time.NewTimer(4 * time.Second)
	defer timer.Stop()
	for {
		select {
		case f := <-p.frames:
			if strings.Contains(f.text, "internal reasoning") {
				t.Fatal("private event leaked")
			}
			for _, row := range f.buttons {
				for _, b := range row {
					if len(b.Data) > 64 {
						t.Fatal(b)
					}
				}
			}
			if strings.Contains(f.text, part) {
				return f
			}
		case <-timer.C:
			t.Fatalf("missing card with %q", part)
		}
	}
}

type a8TestSession struct {
	*controllableAgentSession
	approvals atomic.Int32
	steered   atomic.Int32
}

func (s *a8TestSession) RespondPermission(id string, r PermissionResult) error {
	if id == "one" && r.Behavior == "allow" {
		s.approvals.Add(1)
	}
	return nil
}
func (s *a8TestSession) SteerUserInput(prompt string) (bool, error) {
	s.steered.Add(1)
	if prompt == "no" {
		return false, errors.New("not supported")
	}
	return true, nil
}

func a8TaskFixture(t *testing.T) (*Engine, *a8TestSender, *a8TestSession, *interactiveState, *Session) {
	p := &a8TestSender{frames: make(chan a8TaskFrame, 32)}
	p.n = "test"
	e := NewEngine("p", &stubAgent{}, []Platform{p}, "", LangChinese)
	t.Cleanup(e.cancel)
	s := &a8TestSession{controllableAgentSession: newControllableSession("real-agent-id")}
	session := e.sessions.GetOrCreateActive("test:7")
	state := &interactiveState{platform: p, agentSession: s, replyCtx: "r", busySession: session}
	e.interactiveStates["test:7"] = state
	return e, p, s, state, session
}

func TestA8TaskApprovalResultFold(t *testing.T) {
	e, p, s, state, session := a8TaskFixture(t)
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		e.processInteractiveEvents(state, session, e.sessions, "test:7", "m", time.Now(), nil, nil, "r", 0)
	}()
	first := p.wait(t, a8Running)
	if first.id != 0 {
		t.Fatal("expected new card")
	}
	s.events <- Event{Type: EventThinking, Content: "internal reasoning"}
	s.events <- Event{Type: EventToolUse, ToolName: "shell", ToolInput: "go test"}
	s.events <- Event{Type: EventToolResult, ToolName: "shell", ToolResult: "passed"}
	s.events <- Event{Type: EventPermissionRequest, ToolName: "patch", RequestID: "one", ToolInput: "a.go"}
	prompt := p.wait(t, "请求本次授权")
	allow := strings.TrimPrefix(prompt.buttons[0][0].Data, "cmd:")
	action := func(key, text string) {
		e.ReceiveMessage(p, &Message{SessionKey: key, UserID: "7", Content: text, ReplyCtx: "r"})
	}
	action("test:7", "/a8task allow expired")
	action("test:8", allow)
	action("test:7", "allow all")
	if s.approvals.Load() != 0 {
		t.Fatal("stale approval accepted")
	}
	action("test:7", allow)
	action("test:7", allow)
	if s.approvals.Load() != 1 {
		t.Fatalf("approval count %d", s.approvals.Load())
	}
	s.events <- Event{Type: EventResult, Done: false}
	s.events <- Event{Type: EventResult, Content: "final", Done: true, InputTokens: 51}
	last := p.wait(t, a8Done)
	if last.id != 32 || !strings.Contains(last.text, "51") || strings.Contains(last.text, "go test") {
		t.Fatalf("fold: %s", last.text)
	}
	<-finished
	action("test:7", strings.TrimPrefix(last.buttons[0][0].Data, "cmd:")+" 1")
	expanded := p.wait(t, "go test")
	if expanded.id != 32 || !strings.Contains(expanded.text, "passed") {
		t.Fatal(expanded)
	}
	action("test:7", strings.TrimPrefix(first.buttons[1][1].Data, "cmd:"))
	if s.cancelCalls.Load() != 0 {
		t.Fatal("stale stop")
	}
	for _, out := range p.getSent() {
		if strings.Contains(out, "internal reasoning") {
			t.Fatal("private event sent")
		}
	}
}

func TestA8TaskSteerQueueAndStop(t *testing.T) {
	e, p, s, state, session := a8TaskFixture(t)
	_, locked := session.TryLock()
	if !locked {
		t.Fatal("busy")
	}
	task := e.beginA8Task(state, session, "test:7", time.Now())
	first := p.wait(t, a8Running)
	s.cancelTurnFn = func() error { return nil }
	send := func(content string) {
		e.ReceiveMessage(p, &Message{SessionKey: "test:7", UserID: "7", Content: content, ReplyCtx: "r"})
	}
	send("yes")
	if s.steered.Load() != 1 || session.HistoryLen() != 1 || len(state.pendingMessages) > 0 {
		t.Fatal("steering was not delivered once")
	}
	send("no")
	if s.steered.Load() != 2 || len(state.pendingMessages) != 1 {
		t.Fatal("rejection must queue")
	}
	send("📋任务管理")
	send(strings.TrimPrefix(p.buttonRows[0][0].Data, "cmd:"))
	if len(state.pendingMessages) != 0 {
		t.Fatal("queue item not withdrawn")
	}
	send(strings.TrimPrefix(first.buttons[1][1].Data, "cmd:"))
	p.wait(t, a8Cancelled)
	if task.active() || s.cancelCalls.Load() != 1 {
		t.Fatal("cancel must call CancelTurn")
	}
}

func TestA8TaskBoundedPages(t *testing.T) {
	task := &a8Task{start: time.Now(), phase: a8Running, expanded: true}
	for i := 0; i < 104; i++ {
		task.record(Event{Type: EventToolResult, ToolName: "edit", ToolResult: strings.Repeat("🔵", 5000)})
	}
	text, _ := task.renderLocked(time.Now())
	if task.dropped != 8 || len(utf16.Encode([]rune(text))) >= 4096 {
		t.Fatal("overflow")
	}
	for _, sample := range []string{"export API_KEY=hidden", "Authorization: Bearer token", "12345678:abcdefghijklmnopqrstuvwxyz", "sk-abcdefghijklm", "https://user:pass@host/path"} {
		if !strings.Contains(a8TaskClean(sample, 100), "隐藏") {
			t.Fatalf("unredacted %q", sample)
		}
	}
}
