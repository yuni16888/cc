package core

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A8 adds a collapsible progress message alongside the regular streaming answer.
// The engine remains the sole owner of agent events, approvals and cancellations.
type a8TaskSender interface {
	Platform
	A8Enabled() bool
	A8TaskCard(context.Context, any, int, string, [][]ButtonOption) (int, error)
}

type a8TaskLog struct {
	sync.Mutex
	recent []*a8Task
	mode   string
}

const (
	EventA8Progress EventType = "a8_public_progress"
	a8Done                    = "✅ 本轮结束"
	a8Cancelled               = "已停止"
	a8Failed                  = "执行中断"
	a8Running                 = "🟢 正在执行"
	a8Approval                = "等待审批"
	a8Limit                   = 96
)

type a8Task struct {
	mu                      sync.Mutex
	sendMu                  sync.Mutex
	id, key, agent, session string
	start, end              time.Time
	phase, mode, usage      string
	rates                   A8Pricing
	choice                  a8Choice
	children                []string
	childrenOnly            bool
	approval                *pendingPermission
	details                 bool
	calls                   int
	lines                   []string
	dropped                 int
	expanded                bool
	page                    int           // zero tracks the latest entries
	retry                   chan struct{} // coalesce user-initiated refreshes
	messageID               int           // protected by sendMu
	sender                  a8TaskSender
	target                  any
}

func a8Nonce() string {
	var b [8]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func (e *Engine) beginA8Task(state *interactiveState, s *Session, key string, at time.Time) *a8Task {
	state.mu.Lock()
	p, ok := state.platform.(a8TaskSender)
	if !ok || !p.A8Enabled() {
		state.mu.Unlock()
		return nil
	}
	agent := state.agent
	if agent == nil {
		agent = e.agent
	}
	t := &a8Task{id: a8Nonce(), key: key, agent: a8Assistant(agent), session: s.ID, start: at, phase: a8Running,
		choice: state.a8Turn, sender: p, target: state.replyCtx, retry: make(chan struct{}, 1)}
	if sw, ok := agent.(ModelSwitcher); ok && sw.GetModel() == a8Rates.Model {
		t.rates = a8Rates
	}
	state.a8Current = t
	state.mu.Unlock()
	e.a8Log.Lock()
	t.mode = e.a8Log.mode
	e.a8Log.recent = append([]*a8Task{t}, e.a8Log.recent...)
	// Bound retained history, keeping active turns addressable.
	if len(e.a8Log.recent) > 20 {
		keep := e.a8Log.recent[:20]
		for _, old := range e.a8Log.recent[20:] {
			old.mu.Lock()
			if old.end.IsZero() {
				keep = append(keep, old)
			}
			old.mu.Unlock()
		}
		e.a8Log.recent = keep
	}
	e.a8Log.Unlock()
	go t.run(e)
	return t
}

// Suppress frequent secret formats as well as complete lines containing a
// credential assignment. Never store private reasoning or raw permission JSON.
var a8Sensitive = regexp.MustCompile(`(?i)(?:[\w.-]*(?:token|api[_-]?key|secret|password|passwd|credential|authorization|cookie|private[_ -]?key)["'\x60]*\s*[:= ]|(?:^|\W)(?:bearer\s+|sk-[\w-]{8}|gh[pousr]_[\w-]{10}|github_pat_|\d{6,}:[\w-]{20})|://[^\s/@]+:[^\s/@]+@)`)

func a8TaskClean(s string, n int) string {
	s = truncateRunes(strings.TrimSpace(s), n)
	if a8Sensitive.MatchString(s) {
		return "（可能包含凭据，已隐藏）"
	}
	return s
}

func (t *a8Task) appendLocked(text string) {
	if len(t.lines) >= a8Limit {
		t.lines = t.lines[1:]
		t.dropped++
	}
	t.lines = append(t.lines, fmt.Sprintf("%s  %s", time.Now().Format("15:04:05"), a8TaskClean(text, 685)))
}

func (t *a8Task) record(ev Event) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.end.IsZero() {
		return
	}
	switch ev.Type {
	case EventA8Progress:
		t.appendLocked(ev.Content)
		// The adapter emits this prefix only for verified public collaboration
		// activity. Never infer subagents from tool names or assistant prose.
		if strings.HasPrefix(strings.TrimSpace(ev.Content), "子助手") {
			if len(t.children) >= a8Limit {
				t.children = t.children[1:]
			}
			t.children = append(t.children, t.lines[len(t.lines)-1])
		}
	case EventToolUse:
		t.calls++
		t.appendLocked("调用 " + ev.ToolName + "\n" + formatToolInput(ev.ToolName, ev.ToolInput))
	case EventToolResult:
		msg := strings.TrimSpace(ev.ToolResult)
		if msg == "" {
			msg = ev.Content
		}
		status := ev.ToolStatus
		if ev.ToolExitCode != nil {
			status += fmt.Sprintf(" · 退出码 %d", *ev.ToolExitCode)
		}
		if ev.ToolSuccess != nil {
			if *ev.ToolSuccess {
				status += " · 成功"
			} else {
				status += " · 失败"
			}
		}
		t.appendLocked("结果 " + ev.ToolName + " " + status + "\n" + msg)
	case EventPermissionRequest:
		t.phase = a8Approval
		if len(ev.Questions) > 0 {
			t.phase = "等待回答"
		}
		t.appendLocked(t.phase + " · " + ev.ToolName + "\n" + ev.ToolInput)
	case EventResult:
		t.usage = t.rates.describe(ev)
	}
}

func (t *a8Task) resolved() {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.end.IsZero() {
		t.phase = a8Running
		t.approval = nil
		t.details = false
		t.appendLocked("已处理请求")
		t.wake()
	}
}

func (t *a8Task) finish(phase string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.end.IsZero() {
		return
	}
	t.phase = phase
	t.end = time.Now()
	t.expanded = false
	t.childrenOnly = false
	t.approval = nil
	t.details = false
	t.page = 0
	t.wake()
}

func (t *a8Task) wake() {
	select {
	case t.retry <- struct{}{}:
	default:
	}
}

func a8TaskButton(name, arg string) ButtonOption {
	return ButtonOption{Text: name, Data: "cmd:/a8task " + arg}
}

// renderLocked limits every Telegram page to < 4096 UTF-16 code units even
// when each individual rune is a surrogate pair.
func (t *a8Task) renderLocked(now time.Time) (string, [][]ButtonOption) {
	live := t.end.IsZero()
	if !live {
		now = t.end
	}
	elapsed := max(0, int(now.Sub(t.start).Seconds()))
	text := fmt.Sprintf("A8 AI  ·  %s  ·  %s\n%s  ·  %02d:%02d  ·  工具 %d 次", t.agent, t.session, t.phase, elapsed/60, elapsed%60, t.calls)
	if t.choice.mode != "" {
		label := strings.Replace(t.choice.label(), "仅下个任务", "本次任务", 1)
		text += "\n权限选择　" + label + "  /  " + t.choice.teamLabel()
		if !live && t.choice.scope == "once" {
			text += "\n单次授权已用完，下轮按需审批。"
		}
	}
	if t.phase == a8Cancelled && len(t.children) > 0 {
		text += "\n已请求停止，子助手最终状态请在本机确认。"
	}
	if t.usage != "" {
		text += "\nToken · " + t.usage
	}
	buttons := [][]ButtonOption{}
	if pending := t.approval; pending != nil {
		limit, label := 240, "查看详情"
		if t.details {
			limit, label = 1450, "收起详情"
		}
		text += "\n\n请求本次授权 · " + a8TaskClean(pending.ToolName, 60) + "\n" + a8TaskClean(pending.InputPreview, limit) + "\n请在两分钟内处理，超时将拒绝。"
		buttons = append(buttons, []ButtonOption{
			a8TaskButton("允许本次", "allow "+pending.a8Code),
			a8TaskButton("拒绝", "deny "+pending.a8Code),
			a8TaskButton(label, "detail "+pending.a8Code),
		})
	} else if t.expanded {
		title, op, entries := "执行记录", "show", t.lines
		if t.childrenOnly {
			title, op, entries = "子助手分工", "team", t.children
		}
		pages := max(1, (len(entries)+1)/2)
		page := t.page
		if page <= 0 || page > pages {
			page = pages
		}
		text += fmt.Sprintf("\n\n%s  %d/%d", title, page, pages)
		if t.dropped > 0 && !t.childrenOnly {
			text += fmt.Sprintf(" · 已省略前 %d 条", t.dropped)
		}
		start := (page - 1) * 2
		if len(entries) == 0 {
			text += "\n暂无公开记录"
		}
		for _, item := range entries[start:min(start+2, len(entries))] {
			text += "\n\n" + item
		}
		nav := []ButtonOption{}
		to := func(n int) string { return fmt.Sprintf("%s %s %d", op, t.id, n) }
		if page > 1 {
			nav = append(nav, a8TaskButton("上一页", to(page-1)))
		}
		if page < pages {
			nav = append(nav, a8TaskButton("下一页", to(page+1)))
		}
		if live || page < pages {
			nav = append(nav, a8TaskButton("最新", to(0)))
		}
		nav = append(nav, a8TaskButton("收起", "fold "+t.id))
		buttons = append(buttons, nav)
		if len(t.children) > 0 {
			toggle := a8TaskButton("查看分工", "team "+t.id)
			if t.childrenOnly {
				toggle = a8TaskButton("执行记录", "show "+t.id)
			}
			buttons = append(buttons, []ButtonOption{toggle})
		}
	} else {
		if live && t.mode != "精简" {
			n, budget := 1, 140
			if t.mode == "详细" {
				n, budget = 3, 370
			}
			for _, item := range t.lines[max(0, len(t.lines)-n):] {
				text += "\n\n" + truncateRunes(item, budget)
			}
			if len(t.children) > 0 && t.lines[len(t.lines)-1] != t.children[len(t.children)-1] {
				text += "\n" + truncateRunes(t.children[len(t.children)-1], 165)
			}
		}
		label := "展开执行过程"
		if live {
			label = "展开进度"
		}
		nav := []ButtonOption{a8TaskButton(label, "show "+t.id)}
		if len(t.children) > 0 {
			nav = append(nav, a8TaskButton("查看分工", "team "+t.id))
		}
		nav = append(nav, ButtonOption{Text: "代码变更", Data: "cmd:/diff"})
		buttons = append(buttons, nav)
	}
	if live {
		buttons = append(buttons, []ButtonOption{a8TaskButton("补充要求", "help"), a8TaskButton("停止任务", "stop "+t.id)})
	} else {
		buttons = append(buttons, []ButtonOption{a8TaskButton("任务中心", "list"), a8TaskButton("继续开发", "help"), {"查看权限", "cmd:/a8perm"}})
	}
	return truncateRunes(text, 1940), buttons
}

// One worker per active task. Agent processing never blocks on a progress edit.
// 429 retry_after is handled by the platform's existing retrying bot.
func (t *a8Task) run(e *Engine) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		ended, ok := t.publish(e)
		if ended {
			if !ok {
				select {
				case <-e.ctx.Done():
					return
				case <-ticker.C:
					t.publish(e)
				}
			}
			return
		}
		select {
		case <-e.ctx.Done():
			return
		case <-ticker.C:
		case <-t.retry:
		}
	}
}

func (t *a8Task) publish(e *Engine) (bool, bool) {
	t.sendMu.Lock()
	defer t.sendMu.Unlock()
	t.mu.Lock()
	ended := !t.end.IsZero()
	text, buttons := t.renderLocked(time.Now())
	t.mu.Unlock()
	if e.waitOutgoing(t.sender) != nil {
		return ended, false
	}
	ctx, cancel := context.WithTimeout(e.ctx, compactProgressAPITimeout)
	defer cancel()
	id, err := t.sender.A8TaskCard(ctx, t.target, t.messageID, text, buttons)
	if err != nil {
		slog.Warn("A8 task card unavailable", "task", t.id, "updating", t.messageID != 0)
		return ended, false
	}
	t.messageID = id
	return ended, true
}

func (e *Engine) a8Tasks(p Platform, msg *Message) bool {
	fields := strings.Fields(msg.Content)
	if len(fields) == 0 || fields[0] != "/a8task" && fields[0] != "📋任务管理" {
		return false
	}
	param := func(i int) string {
		if i < len(fields) {
			return fields[i]
		}
		return ""
	}
	action := param(1)
	key := e.interactiveKeyForSessionKey(msg.SessionKey)
	stale := func() { e.reply(p, msg.ReplyCtx, "此操作已过期，请在任务中心刷新。") }
	if action == "allow" || action == "deny" || action == "detail" {
		state, pend := e.lookupPending(key)
		if state == nil || pend == nil || pend.a8Code == "" || pend.a8Code != param(2) {
			stale()
			return true
		}
		if !e.a8CheckPrompt(p, msg, state, pend) {
			stale()
			return true
		}
		if action == "detail" {
			task := pend.a8Task
			task.mu.Lock()
			if task.approval == pend {
				task.details = !task.details
				task.wake()
			}
			task.mu.Unlock()
			return true
		}
		e.handlePendingPermission(p, msg, action, key, pend)
		return true
	}

	e.a8Log.Lock()
	mode := param(2)
	if action == "mode" && (mode == "详细" || mode == "标准" || mode == "精简") {
		e.a8Log.mode = mode
		for _, task := range e.a8Log.recent {
			task.mu.Lock()
			task.mode = mode
			task.mu.Unlock()
		}
	}
	mode = e.a8Log.mode
	if mode == "" {
		mode = "标准"
	}
	var tasks []*a8Task
	var t *a8Task
	for _, task := range e.a8Log.recent {
		if task.key != key {
			continue
		}
		tasks = append(tasks, task)
		if task.id == param(2) {
			t = task
		}
	}
	e.a8Log.Unlock()

	listAction := "list"
	if action == "current" {
		listAction = "current"
		action = "list"
		id := e.sessions.ActiveSessionID(msg.SessionKey)
		if active := e.a8LiveTask(key, id); active != nil {
			action = "view"
			t = active
		} else {
			current := tasks[:0]
			for _, task := range tasks {
				if task.session == id {
					current = append(current, task)
				}
			}
			tasks = current
		}
	}
	switch action {
	case "drop":
		if param(2) == "" {
			stale()
			break
		}
		if _, removed := e.removeQueuedMessage("", key, param(2)); !removed {
			stale()
			break
		}
		e.replyWithButtons(p, msg.ReplyCtx, "已撤回排队消息。", [][]ButtonOption{{a8TaskButton("刷新任务", "list")}})
	case "help":
		e.reply(p, msg.ReplyCtx, "在当前会话直接发送文字、图片或文件。运行中的助手支持实时补充时优先追加文字，其他情况请查看排队提示。若需停止，请点任务上的停止按钮。")
	case "mode":
		e.replyWithButtons(p, msg.ReplyCtx, "执行显示 · "+mode+"\n精简只显示状态，标准显示最近操作，详细显示最近三条。此设置在当前进程内有效，不改变模型上下文。", [][]ButtonOption{
			{a8TaskButton("精简", "mode 精简"), a8TaskButton("标准", "mode 标准"), a8TaskButton("详细", "mode 详细")},
			{a8TaskButton("任务中心", "list"), {Text: "返回首页", Data: "cmd:/a8"}},
		})
	case "", "list":
		page, _ := strconv.Atoi(param(2))
		maxPage := max(1, (len(tasks)+4)/5)
		page = min(max(1, page), maxPage)
		queued := 0
		rows := [][]ButtonOption{}
		if state, _ := e.lookupPending(key); state != nil {
			state.mu.Lock()
			queued = len(state.pendingMessages)
			for i := 0; i < min(queued, 5); i++ {
				item := &state.pendingMessages[i]
				if item.msgSessionKey != "" && item.msgSessionKey != msg.SessionKey {
					continue
				}
				if item.a8Code == "" {
					item.a8Code = a8Nonce()
				}
				label := truncateRunes(a8TaskClean(item.content, 300), 28)
				if label == "" {
					label = "附件"
				}
				rows = append(rows, []ButtonOption{a8TaskButton("撤回排队 · "+label, "drop "+item.a8Code)})
			}
			state.mu.Unlock()
		}
		text := fmt.Sprintf("任务中心 · 最近运行  %d/%d\n当前排队 %d 条 · 本次启动记录", page, maxPage, queued)
		if len(tasks) == 0 {
			text += "\n暂无任务"
		}
		for _, item := range tasks[(page-1)*5 : min(page*5, len(tasks))] {
			item.mu.Lock()
			label := fmt.Sprintf("%s  %s  ·  %s  ·  %s", item.start.Format("15:04"), item.session, item.agent, item.phase)
			item.mu.Unlock()
			rows = append(rows, []ButtonOption{a8TaskButton(label, "view "+item.id)})
		}
		nav := []ButtonOption{}
		if page > 1 {
			nav = append(nav, a8TaskButton("上一页", listAction+" "+strconv.Itoa(page-1)))
		}
		nav = append(nav, a8TaskButton("刷新", listAction+" "+strconv.Itoa(page)))
		if page < maxPage {
			nav = append(nav, a8TaskButton("下一页", listAction+" "+strconv.Itoa(page+1)))
		}
		footer := []ButtonOption{a8TaskButton("执行显示", "mode"), {Text: "返回首页", Data: "cmd:/a8"}}
		if listAction == "current" {
			text = strings.Replace(text, "最近运行", "当前会话", 1)
			footer = append([]ButtonOption{a8TaskButton("全部任务", "list")}, footer...)
		}
		rows = append(rows, nav, footer)
		e.replyWithButtons(p, msg.ReplyCtx, text, rows)
	case "stop", "restorestop":
		if t == nil || !t.active() {
			stale()
			break
		}
		if action == "restorestop" {
			if !e.a8BoundSource(p, msg, true) {
				stale()
				break
			}
			e.a8Revoke(msg.SessionKey)
		}
		if !e.stopInteractiveSessionWithOptions(key, true, t) {
			stale()
			break
		}
		notice := e.i18n.T(MsgExecutionStopped)
		if action == "restorestop" {
			notice += "\n后续任务已恢复按需审批。"
		}
		t.mu.Lock()
		if len(t.children) > 0 {
			notice += "\n已请求停止主助手，子助手的最终状态需在本机确认。"
		}
		t.mu.Unlock()
		e.reply(p, msg.ReplyCtx, notice)
	case "view", "group":
		if t == nil {
			stale()
			break
		}
		// Snapshot navigation stays in the menu. The original card continues to
		// update in place, including its final automatic collapse.
		t.mu.Lock()
		page, expanded, group := t.page, t.expanded, t.childrenOnly
		t.childrenOnly = action == "group"
		t.page, _ = strconv.Atoi(param(3))
		t.expanded = true
		text, rows := t.renderLocked(time.Now())
		t.page, t.expanded, t.childrenOnly = page, expanded, group
		t.mu.Unlock()
		for i, row := range rows {
			for j, b := range row {
				if strings.HasPrefix(b.Data, "cmd:/a8task fold ") {
					rows[i][j] = a8TaskButton("返回列表", "list")
				} else {
					data := strings.Replace(b.Data, "cmd:/a8task show ", "cmd:/a8task view ", 1)
					rows[i][j].Data = strings.Replace(data, "cmd:/a8task team ", "cmd:/a8task group ", 1)
				}
			}
		}
		e.replyWithButtons(p, msg.ReplyCtx, text, rows)
	case "show", "team", "fold":
		if t == nil {
			stale()
			break
		}
		t.mu.Lock()
		t.page, _ = strconv.Atoi(param(3))
		t.expanded = action != "fold"
		t.childrenOnly = action == "team"
		live := t.end.IsZero()
		t.mu.Unlock()
		if live {
			t.wake()
		} else {
			go t.publish(e)
		}

	default:
		stale()
	}
	return true
}

func (e *Engine) a8LiveTask(key, id string) *a8Task {
	e.a8Log.Lock()
	defer e.a8Log.Unlock()
	for _, task := range e.a8Log.recent {
		if task.key == key && task.session == id && task.active() {
			return task
		}
	}
	return nil
}

func (e *Engine) a8Prompt(p Platform, task *a8Task, pend *pendingPermission) {
	task.mu.Lock()
	if !task.end.IsZero() {
		task.mu.Unlock()
		return
	}
	task.approval = pend
	task.details = false
	task.wake()
	task.mu.Unlock()
	e.hooks.Emit(HookEvent{Event: HookEventPermissionRequested, Platform: p.Name(), Content: a8TaskClean(pend.InputPreview, 280), Extra: map[string]any{"tool_name": pend.ToolName}})
}

func (e *Engine) a8CheckPrompt(p Platform, msg *Message, state *interactiveState, pend *pendingPermission) bool {
	task := pend.a8Task
	if task == nil || task.sender != p || !task.active() || !time.Now().Before(pend.a8Expiry) {
		return false
	}
	state.mu.Lock()
	as := state.agentSession
	current := state.a8Current == task && state.pending == pend
	state.mu.Unlock()
	if !current || as == nil || as.CurrentSessionID() != pend.a8Thread {
		return false
	}
	if src, private := p.(a8PrivateSource); private {
		if !src.A8PrivateUpdate(msg.ReplyCtx, true) || src.A8OwnerID() != msg.UserID || !strings.HasPrefix(msg.MessageID, "cb:") {
			return false
		}
		if e.sessions.ActiveSessionID(msg.SessionKey) != task.session {
			return false
		}
	}
	return true
}

func (e *Engine) a8AwaitPrompt(state *interactiveState, pend *pendingPermission) {
	if pend.a8Code == "" {
		<-pend.Resolved
		return
	}
	timer := time.NewTimer(time.Until(pend.a8Expiry))
	defer timer.Stop()
	select {
	case <-pend.Resolved:
		return
	case <-e.ctx.Done():
	case <-timer.C:
	}
	state.mu.Lock()
	if state.pending != pend {
		state.mu.Unlock()
		return
	}
	state.pending = nil
	as := state.agentSession
	state.mu.Unlock()
	if as != nil {
		if err := as.RespondPermission(pend.RequestID, PermissionResult{Behavior: "deny", Message: "Approval expired."}); err != nil {
			slog.Warn("A8: expired approval unavailable")
		}
	}
	pend.resolve()
}

func (t *a8Task) active() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.end.IsZero()
}

// Use only the optional turn-bound API. A generic Send may start another turn
// underneath the active reader. A definitive rejection falls through to the
// ordinary queue; on an ambiguous transport failure do not duplicate a prompt.
func (e *Engine) a8Steer(state *interactiveState, p Platform, msg *Message, session *Session, sessions *SessionManager) bool {
	sender, ok := p.(a8TaskSender)
	if !ok || !sender.A8Enabled() || len(msg.Files)+len(msg.Images) > 0 || strings.TrimSpace(msg.Content) == "" || strings.HasPrefix(msg.Content, "/") {
		return false
	}
	if src, private := p.(a8PrivateSource); private && (!src.A8PrivateUpdate(msg.ReplyCtx, false) || src.A8OwnerID() != msg.UserID || msg.DeliveryLabel != "" || msg.ModeOverride != "" || msg.SilentEmpty) {
		return false
	}
	state.mu.Lock()
	task := state.a8Current
	steer, ok := state.agentSession.(UserInputSteerer)
	available := ok && !state.stopped && state.pending == nil && state.pendingUserInput == nil && len(state.pendingMessages) == 0 && task != nil && task.session == session.ID && task.active()
	state.mu.Unlock()
	if !available {
		return false
	}
	accepted, err := steer.SteerUserInput(msg.Content)
	if !accepted {
		if err != nil {
			lower := strings.ToLower(err.Error())
			if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") || strings.Contains(lower, "eof") || strings.Contains(lower, "closed") {
				e.reply(p, msg.ReplyCtx, "实时补充未收到确认，请检查当前任务后决定是否重发。")
				return true
			}
		}
		return false
	}
	runMessageAccepted(msg)
	session.TouchUserActivity()
	session.AddHistory("user", msg.Content)
	sessions.Save()
	task.mu.Lock()
	if task.end.IsZero() {
		task.appendLocked("已向正在运行的助手补充要求")
	}
	task.mu.Unlock()
	e.reply(p, msg.ReplyCtx, "已实时补充至本轮。")
	return true
}
