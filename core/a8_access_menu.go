package core

import (
	"strings"
	"time"
)

var a8AccessBack = []ButtonOption{{"返回更多", "cmd:/a8 more"}, {"首页", "cmd:/a8"}}

func (e *Engine) a8AccessMenu(p Platform, msg *Message) bool {
	fields := strings.Fields(msg.Content)
	if len(fields) == 0 || (fields[0] != "/a8perm" && fields[0] != "/a8team") {
		return false
	}
	if !e.a8SupportsOptions() {
		hint := "当前助手使用原生权限策略。"
		switch a8Assistant(e.agent) {
		case A8AssistantName("dsh"):
			hint = "DS · DeepSeek Harness 使用 ACP 权限策略。只有助手发出权限请求时，任务卡才显示单次审批。"
		case A8AssistantName("claudecode"):
			hint = "CC · Claude Code 使用默认权限策略。需要批准的工具由助手请求，任务卡可允许本次或拒绝。"
		}
		if fields[0] == "/a8team" {
			hint = a8Assistant(e.agent) + " 的协作由助手自行管理。可在任务中提出分工要求，是否支持取决于本机环境。"
		} else {
			hint += "\n项目自动和完全访问仅适用于支持逐轮校验的 Codex。"
		}
		e.replyWithButtons(p, msg.ReplyCtx, hint, [][]ButtonOption{{{"当前任务", "cmd:/a8task current"}, {"切换助手", "cmd:/a8p agents"}}, a8AccessBack})
		return true
	}
	mutable := len(fields) > 1
	if !e.a8BoundSource(p, msg, mutable) && !(!mutable && e.a8BoundSource(p, msg, true)) {
		e.reply(p, msg.ReplyCtx, "仅限单独连接的本人私聊使用。请检查本机绑定和当前连接。")
		return true
	}
	s := e.sessions.GetOrCreateActive(msg.SessionKey)
	if s.Busy() {
		rows := [][]ButtonOption{{a8TaskButton("查看任务", "list")}}
		if t := e.a8LiveTask(msg.SessionKey, s.ID); t != nil {
			rows[0] = append(rows[0], a8TaskButton("停止并恢复默认", "restorestop "+t.id))
		}
		e.replyWithButtons(p, msg.ReplyCtx, "任务尚未结束。本轮保持原有权限和协作方式。请等待结束或先停止。", rows)
		return true
	}
	text, buttons := e.a8AccessStep(s, e.a8Bind(s, msg.UserID, msg.SessionKey), fields)
	e.replyWithButtons(p, msg.ReplyCtx, text, buttons)
	return true
}

// Every page has a new single-use nonce, stored only in this engine. Even a
// valid old button cannot change a different choice, scope or conversation.
func (e *Engine) a8AccessStep(s *Session, b a8Binding, fields []string) (string, [][]ButtonOption) {
	a := &e.a8Access
	a.Lock()
	defer a.Unlock()
	if a.owner == "" || a.owner != b.owner {
		return "尚未授权此连接管理权限。请先在电脑确认本人绑定。", [][]ButtonOption{a8AccessBack}
	}
	if s.Busy() || e.sessions.ActiveSessionID(b.key) != s.ID || b != e.a8Bind(s, b.owner, b.key) {
		return "任务或会话已变化，请从底部菜单重试。", [][]ButtonOption{a8AccessBack}
	}
	if a.binding != b {
		a.clearLocked()
		a.binding = b
	}
	old := a.pending
	cmd := fields[0]
	action := ""
	expired := func() (string, [][]ButtonOption) {
		return "此操作已失效。请在两分钟内完成新的选择。", [][]ButtonOption{{{"重新选择", "cmd:" + cmd}}, a8AccessBack}
	}
	if len(fields) > 1 {
		if len(fields) != 3 || old.code == "" || fields[2] != old.code || !time.Now().Before(old.expires) {
			return expired()
		}
		action = fields[1]
	}
	a.pending = a8Challenge{}
	button := func(label, action string) ButtonOption {
		return ButtonOption{Text: label, Data: "cmd:" + cmd + " " + action + " " + a.pending.code}
	}
	if cmd == "/a8team" {
		if action != "" {
			if old.stage != "team" || (action != "single" && action != "auto" && action != "parallel") {
				return expired()
			}
			a.choice.team = action
			a.revision++
		}
		a.challengeLocked("team", "", "")
		choice := a.choice.defaults()
		rows := [][]ButtonOption{}
		for _, name := range []string{"single", "auto", "parallel"} {
			label := (a8Choice{team: name}).teamLabel()
			if name == choice.team {
				label = "✓ " + label
			}
			rows = append(rows, []ButtonOption{button(label, name)})
		}
		return "协作方式 · " + choice.teamLabel() + "\n\n单助手　优先由主助手独立完成。\n按需协作　由主助手判断是否分工。\n请求并行　请求拆分独立工作，由主助手汇总。\n\n选择仅表达当前会话的偏好。子助手可能增加用量，实际分工以公开事件为准。", append(rows, a8AccessBack)
	}
	context := truncateRunes(b.project, 50) + "  /  " + b.agent + "  /  " + s.ID
	if b.model != "" {
		context += "\n模型　" + truncateRunes(b.model, 64)
	}
	switch action {
	case "":
		a.challengeLocked("mode", "", "")
		return "执行权限 · " + a.choice.label() + "\n" + context + "\n\n按需审批　默认只读，越界时询问。\n项目自动　可在授权项目内修改、测试，越界操作可能失败。\n完全访问　可读写项目外文件、执行命令和联网，须先在本机开启。", [][]ButtonOption{
			{button("按需审批", "reset"), button("项目自动", "project")},
			{button("完全访问", "full")},
			{button("恢复默认", "reset"), {"首页", "cmd:/a8"}},
		}
	case "reset":
		if old.stage != "mode" && old.stage != "selected" {
			return expired()
		}
		a.choice.mode = ""
		a.choice.scope = ""
		a.revision++
		return "已恢复按需审批。后续任务使用默认权限。", [][]ButtonOption{{{"查看权限", "cmd:/a8perm"}, {"首页", "cmd:/a8"}}}
	case "project", "full":
		if old.stage != "mode" {
			return expired()
		}
		mode, notice := "full-auto", "允许在项目沙箱内修改、构建和测试。仍受目录与网络策略限制。"
		if action == "full" {
			if !a.full {
				return "完全访问 · 等待本机确认\n请先在 Windows 上为「" + b.project + "」打开完全访问开关。当前仍为" + a.choice.label() + "。", [][]ButtonOption{{{"返回权限", "cmd:/a8perm"}}}
			}
			mode, notice = "yolo", "⚠️ 将取消文件沙箱和逐次审批。可读写或删除项目外文件、执行命令、联网，可能导致数据泄露或丢失。"
		}
		a.challengeLocked("scope", mode, "")
		return (a8Choice{mode: mode}).label() + " · 选择有效期\n" + notice + "\n\n仅下个任务　结束、停止或出错后恢复默认。\n当前会话　直到主动恢复、切换会话、项目、助手、模型或重启。", [][]ButtonOption{{button("仅下个任务", "once"), button("当前会话", "session")}, {{"取消", "cmd:/a8perm"}}}
	case "once", "session":
		if old.stage != "scope" || old.mode == "yolo" && !a.full {
			return expired()
		}
		a.challengeLocked("confirm", old.mode, action)
		notice := "项目内的修改与命令将不再逐次询问。"
		if old.mode == "yolo" {
			notice = "⚠️ 可能修改或删除当前 Windows 账号有权访问的任意文件，并可执行命令与联网。"
		}
		return "确认启用" + (a8Choice{mode: old.mode, scope: action}).label() + "？\n" + context + "\n\n" + notice + "主助手及其原生子助手均可能受影响。", [][]ButtonOption{{button("确认启用", "confirm"), {"取消", "cmd:/a8perm"}}}
	case "confirm":
		if old.stage != "confirm" || old.mode == "yolo" && !a.full {
			return expired()
		}
		a.choice.mode = old.mode
		a.choice.scope = old.scope
		a.revision++
		a.challengeLocked("selected", "", "")
		return "已选择 · " + a.choice.label() + "\n" + context + "\n下轮执行前由助手核对实际权限。无法确认时不会启动任务。", [][]ButtonOption{{button("恢复默认", "reset"), {"首页", "cmd:/a8"}}}
	}
	return expired()
}
