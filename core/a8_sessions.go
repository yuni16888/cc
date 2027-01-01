package core

import (
	"crypto/sha256"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

// A8 metadata travels with the local session, never with the agent transcript.
type a8SessionMeta struct {
	Model    string `json:"model,omitempty"`
	Pin      bool   `json:"pinned,omitempty"`
	Favorite bool   `json:"favorite,omitempty"`
	Archive  bool   `json:"archived,omitempty"`
	Note     string `json:"note,omitempty"`
}
type a8SessionDialog struct {
	defaultModel                          string // initial model for this profile, never persisted
	action, target, search, historySearch string
	expires                               time.Time
}
type a8SessionMenu struct {
	*Engine
	p                           Platform
	msg                         *Message
	agent                       Agent
	sm                          *SessionManager
	active                      *Session
	user, interactiveKey, scope string
	dialog                      a8SessionDialog
}

func (m *a8SessionMenu) saveDialog(action, target string) {
	m.dialog.action, m.dialog.target, m.dialog.expires = action, target, time.Now().Add(5*time.Minute)
	m.sm.mu.Lock()
	defer m.sm.mu.Unlock()
	if m.sm.a8Dialogs == nil {
		m.sm.a8Dialogs = make(map[string]a8SessionDialog)
	}
	m.sm.a8Dialogs[m.user] = m.dialog
}

func (e *Engine) a8Sessions(p Platform, msg *Message) bool {
	if msg.IsPermissionResponse || msg.Recalled {
		return false
	}
	text := strings.TrimSpace(msg.Content)
	cmd, args, _ := strings.Cut(text, " ")
	switch cmd {
	case "💬新建聊天":
		cmd = "/new"
	case "📂会话列表":
		cmd = "/a8s"
		args = "list"
	case "📜历史记录":
		cmd = "/a8s"
		args = "hist"
	}
	own := cmd == "/a8s" || cmd == "/new" || cmd == "/switch"
	agent, sm, key, err := e.commandContext(p, msg)
	if err != nil || sm == nil || agent == nil {
		if own {
			e.reply(p, msg.ReplyCtx, "无法读取当前项目，请重新选择。")
		}
		return own
	}
	user := msg.SessionKey
	// Capture the worker's configured default before any button can change it.
	// A new worker reads a fresh default, including edits in Windows settings.
	initial := ""
	if sw, _, enabled := e.a8ProfileModels(agent, msg.UserID); enabled {
		initial = sw.GetModel()
	}
	sm.mu.Lock()
	d, ok := sm.a8Dialogs[user]
	first := d.defaultModel == "" && initial != ""
	if first {
		d.defaultModel = initial
		if sm.a8Dialogs == nil {
			sm.a8Dialogs = make(map[string]a8SessionDialog)
		}
	}
	if ok || first {
		next := d
		next.action = ""
		next.target = ""
		sm.a8Dialogs[user] = next
	}
	sm.mu.Unlock()
	if first {
		// The first text after a restart can itself be a prompt. Never
		// change the model under a running or previously started session.
		e.interactiveMu.Lock()
		live := e.interactiveStates[key] != nil
		e.interactiveMu.Unlock()
		if !live {
			active := sm.GetOrCreateActive(user)
			if !active.Busy() {
				e.a8ApplySessionModel(p, msg, agent, active, initial)
			}
		}
	}
	if !own && (d.action == "delete" || d.action == "" || a8Navigation(text) || len(msg.Images)+len(msg.Files) > 0 || msg.Audio != nil) {
		return false
	}
	m := a8SessionMenu{Engine: e, p: p, msg: msg, agent: agent, sm: sm, active: sm.GetOrCreateActive(user), user: user, interactiveKey: key, dialog: d,
		scope: strings.Join([]string{sm.StorePath(), e.name, agent.Name(), user}, "\x00")}
	if !own {
		if time.Now().After(d.expires) {
			m.tell("输入已超时，内容未发送。请重新操作。")
			return true
		}
		m.input(text)
		return true
	}
	switch cmd {
	case "/new":
		m.activate(nil, nil, strings.TrimSpace(args))
	case "/switch":
		if m.active.Busy() {
			m.busy()
		} else {
			return false
		}
	default:
		fields := append(strings.Fields(args), "", "", "")
		m.route(fields[0], fields[1], fields[2])
		if fields[0] == "brief" && msg.Content != text {
			return false
		}
	}
	return true
}

func (m *a8SessionMenu) tell(text string) { m.reply(m.p, m.msg.ReplyCtx, text) }
func (m *a8SessionMenu) show(text string, rows ...[]ButtonOption) {
	m.replyWithButtons(m.p, m.msg.ReplyCtx, text, rows)
}
func a8sb(label, action string) ButtonOption {
	return ButtonOption{Text: label, Data: "cmd:/a8s " + action}
}
func (m *a8SessionMenu) token(id string) string {
	sum := sha256.Sum256([]byte(m.scope + "\x00" + id))
	return fmt.Sprintf("%x", sum[:10])
}
func (m *a8SessionMenu) find(tok string) *Session {
	for _, s := range m.sm.ListSessions(m.user) {
		if tok == m.token(s.ID) {
			return s
		}
	}
	return nil
}
func (m *a8SessionMenu) stale() {
	m.show("此按钮已过期，请刷新会话列表。", []ButtonOption{a8sb("刷新", "list")})
}
func (m *a8SessionMenu) busy() {
	m.tell("任务仍在运行。为保留执行进度，请等待完成或先停止任务。")
}

func (m *a8SessionMenu) route(op, arg, page string) {
	switch op {
	case "", "list":
		m.list(arg, page)
	case "watch", "follow", "unwatch":
		m.mirrorAction(op, arg)
	case "latest":
		m.latest()
	case "pc", "resume":
		m.desktop(op, arg)
	case "hist", "md", "txt", "native":
		if page != "" && page != m.token(m.active.ID) {
			m.stale()
			return
		}
		m.history(op, arg)
	case "search", "lookup":
		target := "会话标题或备忘关键词"
		if op == "lookup" {
			target = "历史消息关键词"
		}
		m.ask(op, m.token(m.active.ID), target)
	case "brief":
		if arg != m.token(m.active.ID) {
			m.stale()
			return
		}
		if m.active.Busy() {
			m.busy()
			return
		}
		m.msg.Content = "请用简体中文简要总结当前阶段的已完成工作、重要决策、未完成任务与下一步。只输出总结，不修改文件。"
	default:
		s := m.find(arg)
		if s == nil {
			m.stale()
			return
		}
		m.manage(op, s)
	}
}

func (m *a8SessionMenu) ask(op, id, label string) {
	m.saveDialog(op, id)
	m.show("请在 5 分钟内输入"+label+"。", []ButtonOption{{Text: "取消", Data: "cmd:/a8 cancel"}})
}

func (m *a8SessionMenu) input(text string) {
	d := m.dialog
	if text == "" || len([]rune(text)) > 600 {
		m.tell("请输入 1 至 600 个字，请重新操作。")
		return
	}
	s := m.find(d.target)
	if s == nil {
		m.stale()
		return
	}
	switch d.action {
	case "search":
		m.dialog.search = strings.ToLower(text)
		m.saveDialog("", "")
		m.list("search", "")
	case "lookup":
		if s != m.active {
			m.stale()
			return
		}
		m.dialog.historySearch = strings.ToLower(text)
		m.saveDialog("", "")
		m.history("hist", "search")
	case "rename":
		title := a8OneLine(text, 40)
		s.SetName(title)
		if id := s.GetAgentSessionID(); id != "" {
			m.sm.SetSessionName(id, title)
		} else {
			m.sm.Save()
		}
		m.detail(s)
	case "note":
		s.mu.Lock()
		s.A8.Note = text
		s.mu.Unlock()
		m.sm.Save()
		m.detail(s)
	}
}
func a8OneLine(text string, n int) string {
	return truncateHistoryEntry(strings.Join(strings.Fields(text), " "), n)
}
func (m *a8SessionMenu) title(s *Session) string {
	if name := m.sm.GetSessionName(s.GetAgentSessionID()); name != "" {
		return a8OneLine(name, 40)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Name != "" && s.Name != "default" {
		return a8OneLine(s.Name, 40)
	}
	for _, h := range s.History {
		if h.Role == "user" {
			return "对话 · " + a8OneLine(a8TaskClean(h.Content, 100), 26)
		}
	}
	return "新聊天 · " + s.CreatedAt.Format("01-02 15:04")
}

func (m *a8SessionMenu) manage(op string, s *Session) {
	id := m.token(s.ID)
	switch op {
	case "go":
		m.activate(s, nil, "")
		return
	case "rename":
		m.ask(op, id, "新标题（最多 40 字）")
		return
	case "note":
		m.ask(op, id, "阶段备忘、决定与待办（覆盖原备忘，最多 600 字）")
		return
	case "remove", "confirm":
		if s == m.active || s.Busy() {
			m.tell("请先切换到其他会话，再删除已空闲的记录。")
			return
		}
		if op == "remove" {
			m.saveDialog("delete", id)
			m.show("删除「"+m.title(s)+"」的本地历史和备忘？电脑端原始会话将保留。", []ButtonOption{a8sb("确认删除", "confirm "+id), a8sb("取消", "detail "+id)})
			return
		}
		if m.dialog.action != "delete" || m.dialog.target != id || time.Now().After(m.dialog.expires) {
			m.stale()
			return
		}
		m.sm.mu.Lock()
		if m.sm.sessions[s.ID] == s && m.sm.activeSession[m.user] != s.ID && !s.Busy() {
			m.sm.deleteByIDLocked(s.ID)
			delete(m.sm.sessionNames, s.GetAgentSessionID())
			m.sm.saveLocked()
		}
		m.sm.mu.Unlock()
		m.list("", "")
		return
	case "pin", "unpin", "fav", "unfav", "archive", "restore", "clear":
		if op == "archive" && (s == m.active || s.Busy()) {
			m.tell("当前会话或运行中的会话无法归档，请先切换。")
			return
		}
		s.mu.Lock()
		switch op {
		case "pin", "unpin":
			s.A8.Pin = op == "pin"
		case "fav", "unfav":
			s.A8.Favorite = op == "fav"
		case "archive", "restore":
			s.A8.Archive = op == "archive"
		case "clear":
			s.A8.Note = ""
		}
		s.mu.Unlock()
		m.sm.Save()
	case "detail":
	default:
		m.stale()
		return
	}
	m.detail(s)
}

func (m *a8SessionMenu) detail(s *Session) {
	id := m.token(s.ID)
	s.mu.Lock()
	meta, typ, created, updated := s.A8, s.AgentType, s.CreatedAt, s.UpdatedAt
	s.mu.Unlock()
	status := "空闲"
	if s.Busy() {
		status = "运行中"
	}
	if typ == "" {
		typ = m.agent.Name()
	}
	ds := a8ProfileKey(m.agent) == "dsh"
	if ds {
		typ = "DeepSeek Harness"
	}
	model := "未报告"
	if sw, ok := m.agent.(ModelSwitcher); ok && sw.GetModel() != "" {
		model = sw.GetModel()
	}
	t := fmt.Sprintf("%s\n%s · %s · %s\n当前配置模型  %s\n建立  %s\n更新  %s · %d 条本地消息", m.title(s), m.name, typ, status, model, created.Format(time.DateTime), updated.Format(time.DateTime), s.HistoryLen())
	if meta.Model != "" {
		t += "\n会话曾选模型  " + a8OneLine(meta.Model, 160)
	}
	if meta.Note != "" {
		if ds && s == m.active {
			t += "\n\n备忘\n" + a8TaskClean(meta.Note, 160)
		} else {
			t += "\n\n备忘\n" + meta.Note
		}
	}
	reader := a8Reader(m.agent)
	if ds {
		sid := s.GetAgentSessionID()
		if sid != "" && s == m.active && reader.read != nil && m.a8BoundSource(m.p, m.msg, true) {
			entries, _, err := reader.read(m.ctx, sid)
			if m.sm.ActiveSessionID(m.user) != s.ID || s.GetAgentSessionID() != sid || !m.a8BoundSource(m.p, m.msg, true) {
				m.stale()
				return
			}
			if err == nil && len(entries) > 0 {
				t += "\n\nDS 最近对话" + a8RecentText(entries)
			} else {
				t += "\n\n暂时没有可回显的 DS 原生记录。"
				if h := s.GetHistory(2); len(h) > 0 {
					t += "以下为 A8 本地记录。" + a8RecentText(h)
				}
			}
			t += "\n\n请先在电脑关闭这条会话，再发消息继续。"
		} else if h := s.GetHistory(2); len(h) > 0 {
			t += "\n\nA8 本地记录" + a8RecentText(h)
		}
	} else {
		for _, h := range s.GetHistory(2) {
			t += "\n\n" + a8Role(h.Role) + " · " + a8OneLine(h.Content, 140)
		}
	}
	btn := func(label, action string) ButtonOption { return a8sb(label, action+" "+id) }
	pin, fav, archive := btn("置顶", "pin"), btn("收藏", "fav"), btn("归档", "archive")
	if meta.Pin {
		pin = btn("取消置顶", "unpin")
	}
	if meta.Favorite {
		fav = btn("取消收藏", "unfav")
	}
	if meta.Archive {
		archive = btn("移出归档", "restore")
	}
	main := []ButtonOption{btn("切换会话", "go")}
	if s == m.active {
		t = "当前会话 · " + t
		main = []ButtonOption{a8sb("历史", "hist 10 "+id), btn("阶段总结", "brief")}
		if ds && reader.read != nil && len(m.platforms) == 1 && s.GetAgentSessionID() != "" {
			main = []ButtonOption{btn("刷新回显", "detail"), a8sb("本地历史", "hist 10 "+id), btn("阶段总结", "brief")}
		}
		if sid := s.GetAgentSessionID(); sid != "" {
			if reader.read != nil && len(m.platforms) == 1 {
				main = append(main, a8sb("同步电脑", "watch "+m.token("watch:"+s.ID+":"+sid)))
			}
		}
	}
	options := []ButtonOption{btn("编辑备忘", "note"), archive, btn("删除", "remove")}
	if meta.Note != "" {
		options = append(options, btn("清空备忘", "clear"))
	}
	m.show(t, main, []ButtonOption{btn("重命名", "rename"), pin, fav}, options, []ButtonOption{a8sb("会话列表", "list"), {Text: "首页", Data: "cmd:/a8"}})
}

func a8Window(raw string, total, size int, action string) (int, int, string, []ButtonOption) {
	page, _ := strconv.Atoi(raw)
	pages := max(1, (total+size-1)/size)
	page = max(1, min(page, pages))
	jump := func(label string, n int) ButtonOption { return a8sb(label, fmt.Sprintf(action, n)) }
	var nav []ButtonOption
	if page > 1 {
		nav = append(nav, jump("上一页", page-1))
	}
	nav = append(nav, jump("刷新", page))
	if page < pages {
		nav = append(nav, jump("下一页", page+1))
	}
	return (page - 1) * size, min(page*size, total), fmt.Sprintf("%d / %d", page, pages), nav
}
func (m *a8SessionMenu) list(filter, page string) {
	type row struct {
		title, token string
		updated      time.Time
		pin          bool
	}
	var items []row
	name := "本地会话"
	switch filter {
	case "archive":
		name = "归档"
	case "fav":
		name = "收藏"
	case "search":
		name = "搜索 · " + a8OneLine(m.dialog.search, 30)
	default:
		filter = "all"
	}
	for _, s := range m.sm.ListSessions(m.user) {
		s.mu.Lock()
		meta, updated := s.A8, s.UpdatedAt
		s.mu.Unlock()
		title := m.title(s)
		if filter == "search" {
			if m.dialog.search == "" || !strings.Contains(strings.ToLower(title+" "+meta.Note), m.dialog.search) {
				continue
			}
		} else if (filter == "archive") != meta.Archive || filter == "fav" && !meta.Favorite {
			continue
		}
		if meta.Archive {
			title = "已归档 " + title
		}
		if meta.Favorite {
			title = "★ " + title
		}
		if meta.Pin {
			title = "置顶 " + title
		}
		if s == m.active {
			title = "▶ " + title
		}
		items = append(items, row{title, m.token(s.ID), updated, meta.Pin})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if a.pin != b.pin {
			return a.pin
		}
		return a.updated.After(b.updated)
	})
	lo, hi, marker, nav := a8Window(page, len(items), 6, "list "+filter+" %d")
	t := fmt.Sprintf("%s · %s\n%s · %d 个 · %s", m.name, a8Assistant(m.agent), name, len(items), marker)
	var rows [][]ButtonOption
	for _, r := range items[lo:hi] {
		rows = append(rows, []ButtonOption{a8sb(a8OneLine(r.title, 28), "detail "+r.token)})
	}
	pcLabel := "电脑历史"
	if a8ProfileKey(m.agent) == "dsh" {
		pcLabel = "电脑会话"
	}
	if m.a8RecentEnabled {
		rows = append(rows, []ButtonOption{a8sb("最近会话", "latest"), {Text: "新建聊天", Data: "cmd:/new"}})
	}
	rows = append(rows, nav, []ButtonOption{a8sb("本地", "list"), a8sb("收藏", "list fav"), a8sb("归档", "list archive"), a8sb("搜索", "search")}, []ButtonOption{a8sb(pcLabel, "pc"), a8sb("当前会话", "detail "+m.token(m.active.ID)), {Text: "首页", Data: "cmd:/a8"}})
	m.show(t, rows...)
}

// A DSH title may be derived from a prompt. Only expose it to the
// locally bound private owner, and only for the visible ACP results.
func (m *a8SessionMenu) dsLabel(item AgentSessionInfo) string {
	if a8ProfileKey(m.agent) != "dsh" || !m.a8BoundSource(m.p, m.msg, true) {
		return item.Summary
	}
	if r, ok := m.agent.(interface{ A8DSHLabel(string) string }); ok {
		if v := strings.TrimSpace(r.A8DSHLabel(item.ID)); v != "" && !a8Sensitive.MatchString(v) {
			id := []rune(item.ID)
			return a8OneLine(v, 20) + " · " + string(id[max(0, len(id)-5):])
		}
	}
	return item.Summary
}

func (m *a8SessionMenu) desktop(op, arg string) {
	catalog, err := m.agent.ListSessions(m.ctx)
	if err != nil {
		m.tell("读取电脑历史失败，请检查本地助手和授权目录。")
		return
	}
	if m.sm.ActiveSessionID(m.user) != m.active.ID {
		m.stale()
		return
	}
	owners := m.sm.AgentSessionOwners()
	var visible []AgentSessionInfo
	for _, item := range m.applySessionFilter(catalog, m.sm, m.user) {
		if owner, ok := owners[item.ID]; ok && owner != m.user {
			continue
		}
		if item.ID == "" || item.ID == ContinueSession {
			continue
		}
		if op == "resume" && m.token("pc:"+item.ID) == arg {
			item.Summary = m.dsLabel(item)
			m.activate(nil, &item, "")
			return
		}
		visible = append(visible, item)
	}
	if op == "resume" {
		m.stale()
		return
	}
	lo, hi, marker, nav := a8Window(arg, len(visible), 6, "pc %d")
	t := "电脑历史 · " + a8Assistant(m.agent) + " · " + marker + "\n请先在电脑端结束该回合。选择会话后，下一条消息会请求助手恢复。无法接管其他进程。"
	if a8ProfileKey(m.agent) == "dsh" {
		t = "DS · 电脑会话 · " + marker + "\n当前项目，按创建时间从新到旧。先在电脑关闭该会话，再选择。将回显最近问答，发消息时恢复原上下文。"
		if len(visible) == 0 {
			t += "\n请核对 Windows 用户、项目目录和 DS 配置。单独在 A8 填写密钥或中转站时使用独立会话库。"
		}
	}
	if len(visible) == 0 {
		t += "\n未找到可用会话。"
		if a8ProfileKey(m.agent) == "codex" {
			t += "\n这里只列当前项目的本机 Codex 会话。请核对 Windows 用户和项目文件夹。普通 ChatGPT 聊天不会同步。"
		}
	}
	var rows [][]ButtonOption
	for _, item := range visible[lo:hi] {
		name := m.sm.GetSessionName(item.ID)
		if name == "" {
			name = m.dsLabel(item)
		}
		if name == "" {
			name = item.ID
		}
		if !item.ModifiedAt.IsZero() {
			name = item.ModifiedAt.Format("01-02") + " · " + name
		}
		rows = append(rows, []ButtonOption{a8sb(a8OneLine(name, 29), "resume "+m.token("pc:"+item.ID))})
	}
	m.show(t, append(rows, nav, []ButtonOption{a8sb("返回会话列表", "list")})...)
}

func (m *a8SessionMenu) activate(local *Session, external *AgentSessionInfo, name string) {
	if local == m.active {
		m.detail(local)
		return
	}
	if local != nil && local.Busy() {
		m.busy()
		return
	}
	gen, ok := m.active.TryLock()
	if !ok {
		m.busy()
		return
	}
	defer m.active.UnlockWithoutUpdate(gen)
	if m.sm.ActiveSessionID(m.user) != m.active.ID {
		m.stale()
		return
	}
	// Do not let a fast A -> B -> A switch re-enable an old watcher.
	m.a8Mirror.replace("", nil)
	m.a8Revoke(m.user)
	m.cleanupInteractiveState(m.interactiveKey)
	// Restore before exposing the destination as active. For an imported
	// transcript only a previously linked local record has a preference.
	target := local
	if external != nil {
		for _, previous := range m.sm.ListSessions(m.user) {
			if previous.GetAgentSessionID() == external.ID {
				target = previous
				break
			}
		}
	}
	m.a8ApplySessionModel(m.p, m.msg, m.agent, target, m.dialog.defaultModel)
	switch {
	case external != nil:
		s := m.sm.SwitchToAgentSession(m.user, external.ID, m.agent.Name(), external.Summary)
		if hp, ok := m.agent.(HistoryProvider); ok && a8ProfileKey(m.agent) != "dsh" && s.HistoryLen() == 0 {
			if h, err := hp.GetSessionHistory(m.ctx, external.ID, 0); err == nil && s.SeedHistoryIfEmpty(h) {
				m.sm.Save()
			}
		}
		m.active = s
	case local != nil:
		// SwitchSession also matches arbitrary names. Match the exact ID for callbacks.
		m.sm.mu.Lock()
		if m.sm.sessions[local.ID] != local {
			m.sm.mu.Unlock()
			m.stale()
			return
		}
		m.sm.activeSession[m.user] = local.ID
		local.MarkExplicitlyActivated()
		m.sm.saveLocked()
		m.sm.mu.Unlock()
		m.active = local
	default:
		m.active = m.sm.NewSession(m.user, name)
		m.show("已新建聊天。发送第一条消息后，本地助手将启动。", []ButtonOption{a8sb("返回会话列表", "list")})
		return
	}
	m.detail(m.active)
}

// EnableA8SessionPrivacy scopes upstream session menus just like the A8
// computer history menu. Call before connecting any platforms.
func (e *Engine) EnableA8SessionPrivacy() { e.a8PrivateSessions = true }
