package core

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type a8MirrorStub struct {
	a8Capable
	reads atomic.Int32
}

func (*a8MirrorStub) Name() string { return "codex" }
func (a *a8MirrorStub) A8CodexSnapshot(_ context.Context, id string) ([]HistoryEntry, string, error) {
	if id != "native-one" {
		return nil, "", errors.New("wrong thread")
	}
	n := a.reads.Add(1)
	if n < 3 {
		return []HistoryEntry{{Role: "user", Content: "手机消息"}}, "task_started", nil
	}
	return []HistoryEntry{{Role: "user", Content: "电脑消息"}, {Role: "assistant", Content: "api_key=do-not-show"}, {Role: "tool", Content: "internal reasoning"}}, "task_complete", nil
}

func TestA8MirrorCardUpdates(t *testing.T) {
	p := &a8Paired{}
	p.frames = make(chan a8TaskFrame, 8)
	reader := &a8MirrorStub{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		defer close(done)
		a8WatchNative(ctx, a8Reader(reader), "native-one", p, true, "test", func() bool { return ctx.Err() == nil }, 10*time.Millisecond)
	}()
	first := p.wait(t, "手机消息")
	second := p.wait(t, "电脑消息")
	if first.id != 0 || second.id != 32 || strings.Contains(second.text, "do-not-show") || !strings.Contains(second.text, "回合完成") || len(p.frames) != 0 {
		t.Fatal(first, second)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("watch leaked")
	}
}

func TestA8MirrorBoundOwner(t *testing.T) {
	f := pairedA8(t)
	a := &a8MirrorStub{}
	f.agent = a
	f.SetA8CodexHandoff(true)
	if f.agentSessionIdleTimeoutNanos.Load() != int64(5*time.Second) {
		t.Fatal("idle timer not configured")
	}
	f.s.SetAgentSessionID("native-one", "codex")
	f.send("/a8s list", true)
	f.tap("当前会话")
	f.tap("同步电脑")
	if a.reads.Load() != 0 {
		t.Fatal("read before confirmation")
	}
	cmd := f.button("开启同步")
	f.send(cmd, false)
	if a.reads.Load() != 0 {
		t.Fatal("accepted fabricated confirmation")
	}
	f.send(cmd, true)
	frame := f.wait(t, "手机消息")
	stop := strings.TrimPrefix(frame.buttons[0][0].Data, "cmd:")
	f.send(stop, true)
	f.a8Mirror.Lock()
	active := f.a8Mirror.cancel != nil
	f.a8Mirror.Unlock()
	if active {
		t.Fatal("watch not cancelled")
	}
	f.s.SetAgentSessionID("replacement", "codex")
	f.send(cmd, true)
	f.a8Mirror.Lock()
	defer f.a8Mirror.Unlock()
	if f.a8Mirror.cancel != nil {
		t.Fatal("stale button accepted")
	}
}
