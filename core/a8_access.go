package core

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Implemented by the private, locally paired platform only. Reconstructed
// contexts from cron, relay or management are not evidence of a user action.
type a8PrivateSource interface {
	a8TaskSender
	A8OwnerID() string
	A8PrivateUpdate(any, bool) bool
}
type a8OptionSession interface{ SetA8TurnOptions(mode, team string) error }
type a8OptionAgent interface{ A8TurnOptionsSupported() bool }

// Neither the approval flow nor the grant belongs to a serialized Session.
// One Engine owns one live project's launcher identity and execution policy.
type a8AccessState struct {
	sync.Mutex
	owner    string
	full     bool
	revision uint64
	binding  a8Binding
	choice   a8Choice
	pending  a8Challenge
}

type a8Binding struct {
	owner, project, key, agent, model, provider, dir string
	local, thread                                    string
}
type a8Choice struct{ mode, scope, team string }
type a8Challenge struct {
	code, stage, mode, scope string
	expires                  time.Time
}
type a8TurnTicket struct {
	binding  a8Binding
	choice   a8Choice
	revision uint64
}

func (a *a8AccessState) clearLocked() {
	a.binding = a8Binding{}
	a.choice = a8Choice{}
	a.pending = a8Challenge{}
	a.revision++
}

func (e *Engine) SetA8Access(owner string, fullAllowed bool) {
	id, err := strconv.ParseInt(owner, 10, 64)
	if err != nil || id < 1 || strconv.FormatInt(id, 10) != owner {
		owner = ""
	}
	a := &e.a8Access
	a.Lock()
	defer a.Unlock()
	a.clearLocked()
	a.owner = owner
	a.full = owner != "" && fullAllowed
}

func (e *Engine) a8Revoke(key string) {
	a := &e.a8Access
	a.Lock()
	defer a.Unlock()
	if key == "" || a.binding.key == key {
		a.clearLocked()
	}
}

func (e *Engine) a8SupportsOptions() bool {
	cap, ok := e.agent.(a8OptionAgent)
	return ok && cap.A8TurnOptionsSupported()
}

// Require the exact private platform instance and native sender. No fallback
// to admin status, a generic chat ID, project name or injected message fields.
func (e *Engine) a8BoundSource(p Platform, msg *Message, callback bool) bool {
	src, ok := p.(a8PrivateSource)
	if !ok || !src.A8Enabled() || e.multiWorkspace || len(e.platforms) != 1 || e.platforms[0] != p {
		return false
	}
	owner := src.A8OwnerID()
	if owner == "" || owner != msg.UserID || msg.Platform != p.Name() || !src.A8PrivateUpdate(msg.ReplyCtx, callback) {
		return false
	}
	if callback && (!strings.HasPrefix(msg.MessageID, "cb:") || len(msg.MessageID) <= 3) {
		return false
	}
	return msg.SessionKey == p.Name()+":"+owner+":"+owner && e.platformAllows(p, owner, "")
}

func (e *Engine) a8Bind(s *Session, user, key string) a8Binding {
	b := a8Binding{owner: user, project: e.name, key: key, agent: e.agent.Name(), local: s.ID, thread: s.GetAgentSessionID()}
	if sw, ok := e.agent.(ModelSwitcher); ok {
		b.model = sw.GetModel()
	}
	if sw, ok := e.agent.(ProviderSwitcher); ok {
		if provider := sw.GetActiveProvider(); provider != nil {
			b.provider = provider.Name
		}
	}
	if wd, ok := e.agent.(interface{ GetWorkDir() string }); ok {
		b.dir = wd.GetWorkDir()
	}
	return b
}

func (c a8Choice) defaults() a8Choice {
	if c.mode == "" {
		c.mode = "suggest"
	}
	if c.team == "" {
		c.team = "auto"
	}
	return c
}
func (c a8Choice) label() string {
	name := "按需审批"
	switch c.mode {
	case "full-auto":
		name = "项目自动"
	case "yolo":
		name = "完全访问"
	}
	switch c.scope {
	case "once":
		name += " · 仅下个任务"
	case "session":
		name += " · 当前会话"
	}
	return name
}
func (c a8Choice) teamLabel() string {
	switch c.team {
	case "single":
		return "单助手"
	case "parallel":
		return "请求并行"
	}
	return "按需协作"
}

// Reserve the single-use option BEFORE attempting creation/resume. A failure,
// stop or immediate second queued message must not inherit it.
func (e *Engine) a8Reserve(p Platform, msg *Message, s *Session) a8TurnTicket {
	// A genuine menu action (such as a stage summary) can also start a turn.
	if (!e.a8BoundSource(p, msg, false) && !e.a8BoundSource(p, msg, true)) || !e.a8SupportsOptions() || msg.ModeOverride != "" || msg.DeliveryLabel != "" || msg.SilentEmpty {
		return a8TurnTicket{}
	}
	b := e.a8Bind(s, msg.UserID, msg.SessionKey)
	a := &e.a8Access
	a.Lock()
	defer a.Unlock()
	if a.owner == "" || a.owner != b.owner {
		return a8TurnTicket{}
	}
	if a.binding != b {
		a.clearLocked()
		a.binding = b
	}
	a.pending = a8Challenge{}
	ticket := a8TurnTicket{binding: b, choice: a.choice.defaults(), revision: a.revision}
	if a.choice.scope == "once" {
		a.choice.mode = ""
		a.choice.scope = ""
	}
	return ticket
}

func (e *Engine) a8QueuedTicket(q queuedMessage, s *Session) a8TurnTicket {
	return e.a8Reserve(q.platform, &Message{UserID: q.userID, SessionKey: q.msgSessionKey, Platform: q.msgPlatform, MessageID: q.messageID, ReplyCtx: q.replyCtx, SilentEmpty: q.silentEmpty}, s)
}

func (e *Engine) a8ActivateTurn(as AgentSession, p Platform, s *Session, t a8TurnTicket, state *interactiveState) error {
	target, enabled := p.(a8TaskSender)
	enabled = enabled && target.A8Enabled()
	if source, ok := as.(interface{ SetA8Progress(bool) }); ok {
		source.SetA8Progress(enabled)
	}
	state.mu.Lock()
	state.a8Turn = a8Choice{}
	stopped := state.stopped
	state.mu.Unlock()
	if stopped && enabled {
		return errors.New("任务已停止")
	}
	if !enabled || t.binding.owner == "" {
		return nil
	}
	options, ok := as.(a8OptionSession)
	if !ok || !e.a8SupportsOptions() {
		e.a8Revoke(t.binding.key)
		return errors.New("当前助手不支持逐轮策略。已撤销授权，未启动任务")
	}
	now := e.a8Bind(s, t.binding.owner, t.binding.key)
	// A newly created local conversation learns its native ID at first start.
	// Any replacement of a *known* ID (including resume failure) is a mismatch.
	expected := t.binding
	if expected.thread == "" {
		expected.thread = now.thread
	}
	a := &e.a8Access
	a.Lock()
	src, private := p.(a8PrivateSource)
	valid := private && len(e.platforms) == 1 && e.platforms[0] == p && src.A8OwnerID() == now.owner &&
		a.owner == now.owner && a.binding == t.binding && t.revision == a.revision &&
		now == expected && now.thread != "" && now.thread == as.CurrentSessionID() &&
		e.sessions.ActiveSessionID(now.key) == s.ID && (t.choice.mode != "yolo" || a.full)
	if valid {
		a.binding = now
	} else {
		a.clearLocked()
	}
	a.Unlock()
	if !valid {
		return errors.New("会话或授权已变化，未启动任务。请检查当前会话后重新发送")
	}
	if err := options.SetA8TurnOptions(t.choice.mode, t.choice.team); err != nil {
		e.a8Revoke(now.key)
		return fmt.Errorf("助手拒绝本轮设置，已撤销授权：%w", err)
	}
	state.mu.Lock()
	state.a8Turn = t.choice
	state.mu.Unlock()
	return nil
}

func (a *a8AccessState) challengeLocked(stage, mode, scope string) string {
	a.pending = a8Challenge{code: a8Nonce(), stage: stage, mode: mode, scope: scope, expires: time.Now().Add(2 * time.Minute)}
	return a.pending.code
}

func (e *Engine) a8AccessSummary(p Platform, msg *Message, s *Session) string {
	if !e.a8SupportsOptions() {
		return "执行权限　助手原生策略"
	}
	b := e.a8Bind(s, msg.UserID, msg.SessionKey)
	a := &e.a8Access
	a.Lock()
	defer a.Unlock()
	if a.owner == "" || a.owner != b.owner || len(e.platforms) != 1 || e.platforms[0] != p {
		return "执行权限　受限运行"
	}
	choice := a8Choice{}
	if a.binding == b {
		choice = a.choice
	}
	return "下轮权限　" + choice.label() + "\n协作偏好　" + choice.teamLabel()
}
