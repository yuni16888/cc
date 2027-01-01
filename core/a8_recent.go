package core

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The adapter must validate native identity, project and modification times.
// Listing must not resume, lock or prompt any candidate.
type a8RecentCatalog interface {
	A8RecentSessions(context.Context) ([]AgentSessionInfo, error)
}
type a8StartupPlatform interface {
	a8PrivateSource
	SetA8Startup(func(context.Context) string)
}

// EnableA8Recent is wired before polling, only for a single paired owner.
// Telegram reconnects do not reset a manual choice or an empty new chat.
func (e *Engine) EnableA8Recent() {
	if !e.a8PrivateSessions || e.multiWorkspace || len(e.platforms) != 1 || !a8HandoffAgent(e.agent) {
		return
	}
	p := e.platforms[0]
	src, ok := p.(a8StartupPlatform)
	if !ok || !src.A8Enabled() || p.Name() != "telegram" {
		return
	}
	owner := src.A8OwnerID()
	if owner == "" || !e.platformAllows(p, owner, "") {
		return
	}
	if _, ok := e.agent.(a8RecentCatalog); !ok {
		return
	}
	key := "telegram:" + owner + ":" + owner
	e.a8RecentEnabled = true
	e.sessions.protectUnreadable = true
	src.SetA8Startup(func(ctx context.Context) string {
		const failed = "未能确定最近会话，保留原选择。请点「会话」核对或点「新建」。"
		sm := e.sessions
		if sm.loadFailed {
			return "A8 会话文件读取失败，已暂停保存。请在电脑上检查或恢复备份。"
		}
		before := sm.ActiveSessionID(key)
		item, err := e.a8Latest(ctx, sm, key)
		if err != nil || ctx.Err() != nil || before != sm.ActiveSessionID(key) || !e.platformAllows(p, owner, "") {
			return failed
		}
		if item == nil {
			if before != "" && sm.GetOrCreateActive(key).GetAgentSessionID() != "" {
				return failed
			}
			return "暂无可用历史，直接发消息开始新聊天。"
		}
		// No polling has begun. Never fetch messages for the welcome notification.
		if before != "" {
			active := sm.GetOrCreateActive(key)
			gen, locked := active.TryLock()
			if !locked {
				return failed
			}
			defer active.UnlockWithoutUpdate(gen)
			if sm.ActiveSessionID(key) != before {
				return failed
			}
		}
		chosen := sm.SwitchToAgentSession(key, item.ID, e.agent.Name(), item.Summary)
		if before != chosen.ID {
			if guard, ok := p.(interface{ A8SessionChanged() }); ok {
				guard.A8SessionChanged()
			}
		}
		return fmt.Sprintf("已选最近会话 · %s\n发送消息继续，或点「新建」。", item.ModifiedAt.Local().Format("01-02 15:04"))
	})
}

func (e *Engine) a8Latest(ctx context.Context, sm *SessionManager, key string) (*AgentSessionInfo, error) {
	invalid := errors.New("cannot determine latest session")
	catalog, ok := e.agent.(a8RecentCatalog)
	if !ok || !e.a8RecentEnabled || sm.loadFailed || sm.AgentSessionOwners() == nil {
		return nil, invalid
	}
	rows, err := catalog.A8RecentSessions(ctx)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	excluded := map[string]bool{}
	for _, s := range sm.ListSessions(key) {
		s.mu.Lock()
		if s.A8.Archive || s.busy {
			excluded[s.AgentSessionID] = true
			for _, old := range s.PastAgentSessionIDs {
				excluded[old] = true
			}
		}
		s.mu.Unlock()
	}
	var pick *AgentSessionInfo
	tied := false
	for _, r := range e.applySessionFilter(rows, sm, key) {
		if r.ID == "" || r.ID == ContinueSession || excluded[r.ID] {
			continue
		}
		if r.ModifiedAt.IsZero() || r.ModifiedAt.After(time.Now().Add(time.Minute)) {
			return nil, invalid
		}
		if pick == nil || r.ModifiedAt.After(pick.ModifiedAt) {
			pick = &r
			tied = false
		} else if r.ID != pick.ID && r.ModifiedAt.Equal(pick.ModifiedAt) {
			tied = true
		}
	}
	if tied {
		return nil, invalid
	}
	if pick != nil {
		pick.Summary = a8OneLine(a8TaskClean(pick.Summary, 90), 70)
	}
	return pick, nil
}

func (m *a8SessionMenu) latest() {
	if !m.a8RecentEnabled || !m.a8BoundSource(m.p, m.msg, true) {
		m.stale()
		return
	}
	if m.active.Busy() {
		m.busy()
		return
	}
	item, err := m.a8Latest(m.ctx, m.sm, m.user)
	if err != nil || item == nil {
		m.show("未找到唯一的最近会话，已保留原选择。", []ButtonOption{a8sb("选择电脑会话", "pc"), {Text: "新建", Data: "cmd:/new"}})
		return
	}
	if m.sm.ActiveSessionID(m.user) != m.active.ID || !m.a8BoundSource(m.p, m.msg, true) {
		m.stale()
		return
	}
	if m.active.GetAgentSessionID() == item.ID {
		m.detail(m.active)
		return
	}
	item.Summary = m.dsLabel(*item)
	m.activate(nil, item, "")
}
