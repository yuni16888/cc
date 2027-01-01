package core

import (
	"context"
	"strings"
	"sync"
	"time"
)

// A mirror only reads the approved native thread. It never opens a second
// app-server, replays prompts or writes a duplicate to the bridge history.
type a8NativeReader struct {
	label string
	read  func(context.Context, string) ([]HistoryEntry, string, error)
}

func a8Reader(a Agent) a8NativeReader {
	switch a8ProfileKey(a) {
	case "codex":
		if r, ok := a.(interface {
			A8CodexSnapshot(context.Context, string) ([]HistoryEntry, string, error)
		}); ok {
			return a8NativeReader{"Codex", r.A8CodexSnapshot}
		}
	case "dsh":
		if r, ok := a.(interface {
			A8DSHSnapshot(context.Context, string) ([]HistoryEntry, string, error)
		}); ok {
			return a8NativeReader{"DS", r.A8DSHSnapshot}
		}
	}
	return a8NativeReader{}
}

type a8Mirror struct {
	sync.Mutex
	id     string
	cancel context.CancelFunc
}

func (m *a8Mirror) replace(id string, cancel context.CancelFunc) {
	m.Lock()
	defer m.Unlock()
	if m.cancel != nil {
		m.cancel()
	}
	m.id, m.cancel = id, cancel
}
func (m *a8Mirror) stop(id string) bool {
	m.Lock()
	defer m.Unlock()
	if id == "" || m.id != id || m.cancel == nil {
		return false
	}
	m.cancel()
	m.id, m.cancel = "", nil
	return true
}

func (m *a8SessionMenu) mirrorAction(op, token string) {
	if !m.a8BoundSource(m.p, m.msg, true) {
		m.stale()
		return
	}
	if op == "unwatch" {
		if m.a8Mirror.stop(token) {
			m.tell("已停止同步。会话仍然保留。")
		} else {
			m.stale()
		}
		return
	}
	thread := m.active.GetAgentSessionID()
	reader := a8Reader(m.agent)
	if reader.read == nil || thread == "" || token != m.token("watch:"+m.active.ID+":"+thread) || m.sm.ActiveSessionID(m.user) != m.active.ID {
		m.stale()
		return
	}
	if op == "watch" {
		m.show("同步当前 "+reader.label+" 会话？\n接下来 30 分钟，每 5 秒检查一次电脑保存的公开进度和最近 4 条消息。有变化时更新同一张卡片。聊天内容会发到本人的 Telegram，切换会话后停止。请勿在对话中输入密钥。\n\n两端可看同一条记录。一次只能在一端发消息，不会创建分支。", []ButtonOption{a8sb("开启同步", "follow "+token), a8sb("返回", "detail "+m.token(m.active.ID))})
		return
	}
	// Keep an immutable copy of the routing fields, not the incoming message.
	msg := Message{UserID: m.msg.UserID, SessionKey: m.user, Platform: m.msg.Platform, MessageID: m.msg.MessageID, ReplyCtx: m.msg.ReplyCtx}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Minute)
	id := a8Nonce()
	m.a8Mirror.replace(id, cancel)
	current := func() bool {
		return ctx.Err() == nil && m.a8BoundSource(m.p, &msg, true) && m.sm.ActiveSessionID(m.user) == m.active.ID && m.active.GetAgentSessionID() == thread
	}
	go func() {
		defer cancel()
		defer m.a8Mirror.stop(id)
		a8WatchNative(ctx, reader, thread, m.p.(a8TaskSender), msg.ReplyCtx, id, current, 5*time.Second)
	}()
}

func a8WatchNative(ctx context.Context, reader a8NativeReader, thread string, sender a8TaskSender, target any, id string, current func() bool, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	messageID := 0
	last := ""
	for current() {
		entries, status, err := reader.read(ctx, thread)
		if !current() {
			return
		}
		text := a8SnapshotText(reader.label, entries, status, err)
		if text != last {
			sendCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
			next, sendErr := sender.A8TaskCard(sendCtx, target, messageID, text, [][]ButtonOption{{a8sb("停止同步", "unwatch "+id)}})
			cancel()
			if sendErr != nil || next <= 0 {
				return
			}
			messageID, last = next, text
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

func a8SnapshotText(label string, entries []HistoryEntry, status string, err error) string {
	title := label + " · 同一会话\n"
	if err != nil {
		return title + "暂时无法读取当前项目的会话记录，将自动重试。"
	}
	phase := "暂无进度记录"
	switch status {
	case "task_started":
		phase = "回合开始"
	case "task_complete":
		phase = "回合完成"
	case "turn_aborted":
		phase = "回合中断"
	}
	var b strings.Builder
	b.WriteString(title + "最近记录 · " + phase)
	b.WriteString(a8RecentText(entries))
	b.WriteString("\n\n每 5 秒检查 · 30 分钟后自动停止")
	return b.String()
}

func a8RecentText(entries []HistoryEntry) string {
	var b strings.Builder
	for _, item := range entries[max(0, len(entries)-4):] {
		if item.Role != "user" && item.Role != "assistant" {
			continue
		}
		b.WriteString("\n\n" + a8Role(item.Role) + " · " + a8TaskClean(item.Content, 360))
	}
	return b.String()
}
