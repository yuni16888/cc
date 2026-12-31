// Chinese-only A8 overlay. The original command handlers retain ownership
// of role checks, workspace resolution, model changes and session lifecycle.
package core

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
)

func A8Keyboard() [][]string {
	return [][]string{{"💬 新建", "📂 会话", "🧠 模型"}, {"🔐 权限", "📋 任务", "••• 更多"}}
}

// Telegram remembers the old reply keyboard until the next /start.
func legacyA8Keyboard() [][]string {
	return [][]string{
		{"💬新建聊天", "📂会话列表", "📜历史记录"},
		{"🧠切换模型", "🤖切换助手", "📁项目管理"},
		{"📋任务管理", "📊用量统计", "⚙️系统设置"},
		{"🛑停止任务", "🏠返回首页"},
	}
}
func A8KeyboardButton(text string) bool {
	for _, row := range append(A8Keyboard(), legacyA8Keyboard()...) {
		if slices.Contains(row, text) {
			return true
		}
	}
	return false
}
func a8Navigation(text string) bool {
	return strings.HasPrefix(text, "/") || text == "取消" || A8KeyboardButton(text)
}

func (e *Engine) a8Menu(p Platform, msg *Message) bool {
	feature, ok := p.(interface{ A8Enabled() bool })
	if !ok || !feature.A8Enabled() || msg.Audio != nil || msg.Location != nil || len(msg.Images)+len(msg.Files) > 0 || msg.IsPermissionResponse {
		return false
	}
	text := strings.TrimSpace(msg.Content)
	switch text {
	case "💬 新建":
		text = "💬新建聊天"
	case "📂 会话":
		text = "📂会话列表"
	case "🧠 模型":
		text = "🧠切换模型"
	case "🔐 权限":
		text = "/a8perm"
	case "📋 任务":
		text = "/a8task current"
	case "••• 更多":
		text = "/a8 more"
	}
	if a8Navigation(text) {
		msg.Content = text
		if !strings.HasPrefix(text, "/a8perm") && !strings.HasPrefix(text, "/a8team") {
			e.a8Access.Lock()
			if e.a8Access.binding.key == msg.SessionKey {
				e.a8Access.pending = a8Challenge{}
			}
			e.a8Access.Unlock()
		}
		a8ModelSearch.Delete(a8ModelKey{e, msg.SessionKey})
	}
	if e.a8Sessions(p, msg) || e.a8AccessMenu(p, msg) || e.a8Tasks(p, msg) || e.a8Profiles(p, msg) {
		return true
	}
	if strings.TrimSpace(msg.Content) != text {
		return false
	}
	switch text {
	case "/start", "/a8", "🏠返回首页", "/a8 cancel", "取消":
		e.a8Home(p, msg)
	case "/a8 more":
		e.replyWithButtons(p, msg.ReplyCtx, "更多功能\n"+truncateRunes(e.name, 60)+"  ·  "+a8Assistant(e.agent), [][]ButtonOption{
			{{"历史记录", "cmd:/a8s hist"}, {"项目管理", "cmd:/a8p projects"}},
			{{"切换助手", "cmd:/a8p agents"}, {"协作方式", "cmd:/a8team"}},
			{{"用量统计", "cmd:/a8 usage"}, {"显示设置", "cmd:/a8 settings"}},
			{{"返回首页", "cmd:/a8"}},
		})
	case "⚙️系统设置", "/a8 settings":
		e.replyWithButtons(p, msg.ReplyCtx, "A8 AI · 系统设置\n密钥、项目授权与账号绑定请在电脑端管理。", [][]ButtonOption{
			{{"执行显示", "cmd:/a8task mode"}, {"推理强度", "cmd:/a8 effort"}},
			{{"执行权限", "cmd:/a8perm"}, {"协作方式", "cmd:/a8team"}},
			{{"连接诊断", "cmd:/doctor"}, {"运行状态", "cmd:/status"}},
			{{"助手技能", "cmd:/skills"}, {"项目记忆", "cmd:/memory"}},
			{{"帮助", "cmd:/help"}, {"返回首页", "cmd:/a8"}},
		})
	case "/a8 effort":
		e.handleCommand(p, msg, "/reasoning")
	case "📊用量统计", "/a8 usage":
		key := e.interactiveKeyForSessionKey(msg.SessionKey)
		text := "用量统计 · 当前连接最近 5 轮\n仅显示助手上报的用量。估算不含缓存或服务附加费。"
		e.a8Log.Lock()
		count := 0
		for _, t := range e.a8Log.recent {
			if t.key != key {
				continue
			}
			t.mu.Lock()
			usage := t.usage
			if usage == "" {
				usage = "暂无可靠用量"
			}
			text += "\n\n" + t.start.Format("15:04") + " · " + t.session + " · " + usage
			t.mu.Unlock()
			count++
			if count == 5 {
				break
			}
		}
		e.a8Log.Unlock()
		if count == 0 {
			text += "\n暂无任务"
		}
		e.replyWithButtons(p, msg.ReplyCtx, text, [][]ButtonOption{{{"原生用量", "cmd:/usage"}, {"刷新", "cmd:/a8 usage"}, {"首页", "cmd:/a8"}}})
	case "🛑停止任务":
		e.handleCommand(p, msg, "/stop")
	default:
		if text == "🧠切换模型" || strings.HasPrefix(text, "/a8m ") || text == "/a8m" {
			e.a8Models(p, msg, strings.Fields(text)[1:], "")
		} else if until, pending := a8ModelSearch.LoadAndDelete(a8ModelKey{e, msg.SessionKey}); pending && time.Now().Before(until.(time.Time)) {
			e.a8Models(p, msg, nil, truncateRunes(text, 80))
		} else if strings.HasPrefix(text, "/a8") {
			e.reply(p, msg.ReplyCtx, "此按钮已过期，请从底部菜单重试。")
		} else {
			return false
		}
	}
	return true
}

func (e *Engine) a8Home(p Platform, msg *Message) {
	a, sm, _, err := e.commandContext(p, msg)
	if err != nil {
		e.reply(p, msg.ReplyCtx, e.i18n.Tf(MsgWsResolutionError, err))
		return
	}
	s := sm.GetOrCreateActive(msg.SessionKey)
	name := sm.GetSessionName(s.GetAgentSessionID())
	if name == "" {
		name = s.GetName()
	}
	if name == "" {
		name = s.ID
	}
	model := "助手默认"
	if ms, ok := a.(ModelSwitcher); ok && ms.GetModel() != "" {
		model = ms.GetModel()
	}
	status := "空闲"
	if s.Busy() {
		status = "执行中"
	}
	text := fmt.Sprintf("A8 AI   ·   电脑在线\n\n助手　%s\n模型　%s\n项目　%s\n会话　%s\n任务　%s\n\n已运行 %s", a8Assistant(a), truncateRunes(model, 80), truncateRunes(e.name, 50), truncateRunes(name, 48), status, formatDurationI18n(time.Since(e.startedAt), LangChinese))
	text += "\n" + e.a8AccessSummary(p, msg, s)
	if sender, ok := p.(interface {
		A8Home(context.Context, any, string) error
	}); ok {
		if err := e.waitOutgoing(p); err != nil {
			return
		}
		if err := sender.A8Home(e.ctx, msg.ReplyCtx, text); err == nil {
			return
		} else {
			slog.Warn("A8: home unavailable", "error", err)
		}
	}
	e.reply(p, msg.ReplyCtx, text)
}
