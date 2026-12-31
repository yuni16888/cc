package core

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type a8ModelKey struct {
	engine  *Engine
	session string
}

var a8ModelSearch sync.Map // a8ModelKey → deadline for the next search term
var a8ModelQueries sync.Map
var a8ModelPrefsMu sync.Mutex

type a8ModelPrefs struct {
	Favorites []string
	Recent    []string
}

func a8Preferences(path, action, id string) (a8ModelPrefs, error) {
	a8ModelPrefsMu.Lock()
	defer a8ModelPrefsMu.Unlock()
	var prefs a8ModelPrefs
	if path == "" {
		return prefs, nil
	}
	path += ".a8-models.json"
	raw, err := os.ReadFile(path)
	if err == nil {
		if err = json.Unmarshal(raw, &prefs); err != nil {
			return prefs, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return prefs, err
	}
	switch action {
	case "star":
		if i := slices.Index(prefs.Favorites, id); i < 0 {
			prefs.Favorites = append(prefs.Favorites, id)
		} else {
			prefs.Favorites = slices.Delete(prefs.Favorites, i, i+1)
		}
	case "recent":
		prefs.Recent = append([]string{id}, slices.DeleteFunc(prefs.Recent, func(s string) bool { return s == id })...)
		prefs.Recent = prefs.Recent[:min(12, len(prefs.Recent))]
	default:
		return prefs, nil
	}
	data, err := json.Marshal(prefs)
	if err != nil {
		return prefs, err
	}
	return prefs, AtomicWriteFile(path, data, 0600)
}

// Short stable identifiers keep callbacks below 64 bytes and avoid switching
// by a stale list index when the provider returns models in a new order.
func a8ModelID(group, name string) string {
	sum := sha256.Sum256([]byte(group + "\x00" + name))
	return fmt.Sprintf("%x", sum[:10])
}

func (e *Engine) a8Models(p Platform, msg *Message, args []string, query string) {
	if e.disabledCmdsFor(msg.UserID)["model"] {
		e.handleCommand(p, msg, "/model")
		return
	}
	key := a8ModelKey{e, msg.SessionKey}
	action, filter, target := "page", "all", ""
	page := 0
	if query != "" {
		filter = "find"
		a8ModelQueries.Store(key, query)
	}
	if len(args) > 0 {
		action = args[0]
	}
	if len(args) > 1 {
		filter = args[1]
	}
	if filter != "find" && filter != "all" && filter != "recent" && filter != "fav" {
		filter = "all"
	}
	if len(args) > 2 {
		page, _ = strconv.Atoi(args[2])
	}
	if len(args) > 3 {
		target = args[3]
	}
	if action == "search" {
		a8ModelSearch.Store(key, time.Now().Add(2*time.Minute))
		e.replyWithButtons(p, msg.ReplyCtx, "请在两分钟内发送模型名或别名的一部分。", [][]ButtonOption{{{"取消", "cmd:/a8m"}}})
		return
	}
	if filter == "find" {
		saved, _ := a8ModelQueries.Load(key)
		query, _ = saved.(string)
	} else {
		a8ModelQueries.Delete(key)
	}
	agent, sm, _, err := e.commandContext(p, msg)
	if err != nil {
		e.reply(p, msg.ReplyCtx, e.i18n.Tf(MsgWsResolutionError, err))
		return
	}
	sw, ok := agent.(ModelSwitcher)
	if !ok {
		e.reply(p, msg.ReplyCtx, e.i18n.T(MsgModelNotSupported))
		return
	}
	group := agent.Name()
	if ps, ok := agent.(ProviderSwitcher); ok {
		if provider := ps.GetActiveProvider(); provider != nil {
			group += "/" + provider.Name
		}
	}
	ctx, cancel := context.WithTimeout(e.ctx, 10*time.Second)
	defer cancel()
	models := sw.AvailableModels(ctx)
	if action == "pick" || action == "star" {
		index := slices.IndexFunc(models, func(m ModelOption) bool { return a8ModelID(group, m.Name) == target })
		if index < 0 {
			e.reply(p, msg.ReplyCtx, "模型或供应商已变更，请刷新列表。")
			return
		}
		if action == "pick" {
			name := models[index].Name
			var selected *Session
			if _, _, enabled := e.a8ProfileModels(agent, msg.UserID); enabled {
				selected = sm.GetOrCreateActive(msg.SessionKey)
			}
			// Keep the upstream persistence, deferred restart and resume behavior.
			e.cmdModel(p, msg, []string{"switch", name})
			if sw.GetModel() == name {
				if selected != nil && sm.ActiveSessionID(msg.SessionKey) == selected.ID {
					selected.mu.Lock()
					selected.A8.Model = name
					selected.mu.Unlock()
					sm.Save()
				}
				if _, err := a8Preferences(sm.StorePath(), "recent", target); err != nil {
					slog.Warn("A8: recording model selection failed", "error", err)
				}
			}
			return
		}
	}
	if action != "star" {
		action = "page"
	}
	prefs, err := a8Preferences(sm.StorePath(), action, target)
	if err != nil {
		e.reply(p, msg.ReplyCtx, "模型偏好保存或读取失败，请检查数据目录。")
		return
	}
	if filter == "recent" {
		var recent []ModelOption
		for _, id := range prefs.Recent {
			if i := slices.IndexFunc(models, func(m ModelOption) bool { return a8ModelID(group, m.Name) == id }); i >= 0 {
				recent = append(recent, models[i])
			}
		}
		models = recent
	}
	var visible []ModelOption
	for _, m := range models {
		if filter == "fav" && !slices.Contains(prefs.Favorites, a8ModelID(group, m.Name)) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(m.Name+" "+m.Alias), strings.ToLower(query)) {
			continue
		}
		visible = append(visible, m)
	}
	const size = 6
	pages := max(1, (len(visible)+size-1)/size)
	page = max(0, min(page, pages-1))
	current := sw.GetModel()
	if current == "" {
		current = "助手默认"
	}
	displayGroup := a8Assistant(agent) + strings.TrimPrefix(group, agent.Name())
	title := fmt.Sprintf("切换模型 · %s\n当前 %s\n第 %d / %d 页，共 %d 个", truncateRunes(displayGroup, 64), truncateRunes(current, 96), page+1, pages, len(visible))
	if len(e.platforms) > 1 {
		title += "\n多个平台共享此助手，切换模型会影响各平台后续任务。会话模型自动恢复已关闭。"
	}
	if query != "" {
		title += "\n搜索 " + query
	}
	if len(models) == 0 && a8Assistant(agent) == A8AssistantName("dsh") {
		title += "\n首次连接需要助手返回模型目录。请先发送一条任务，随后点「全部」刷新。"
	} else if len(visible) == 0 {
		title += "\n无匹配项，试试刷新或切回全部。"
	}
	rows := [][]ButtonOption{{{"全部", "cmd:/a8m"}, {"收藏", "cmd:/a8m page fav"}, {"最近", "cmd:/a8m page recent"}, {"搜索", "cmd:/a8m search"}}}
	for _, m := range visible[page*size : min((page+1)*size, len(visible))] {
		id := a8ModelID(group, m.Name)
		label := m.Name
		if m.Alias != "" {
			label = m.Alias + " · " + label
		}
		if m.Name == current {
			label = "✓ " + label
		}
		star := "☆"
		if slices.Contains(prefs.Favorites, id) {
			star = "★"
		}
		tail := fmt.Sprintf(" %s %d %s", filter, page, id)
		rows = append(rows, []ButtonOption{{truncateRunes(label, 46), "cmd:/a8m pick" + tail}, {star, "cmd:/a8m star" + tail}})
	}
	var nav []ButtonOption
	move := func(label string, to int) {
		nav = append(nav, ButtonOption{label, fmt.Sprintf("cmd:/a8m page %s %d", filter, to)})
	}
	if page > 0 {
		move("上一页", page-1)
	}
	move("刷新", page)
	if page+1 < pages {
		move("下一页", page+1)
	}
	rows = append(rows, nav, []ButtonOption{{"推理强度", "cmd:/a8 effort"}, {"返回首页", "cmd:/a8"}})
	e.replyWithButtons(p, msg.ReplyCtx, title, rows)
}

// The default reasoning command resets all history. A8 uses the same restart
// boundary as /model, so the next turn can resume the real agent thread.
func (e *Engine) a8EffortChanged(p Platform, msg *Message, target string) {
	key := e.interactiveKeyForSessionKey(msg.SessionKey)
	if !e.deferRestartIfTurnInFlight(key) {
		e.cleanupInteractiveState(key)
	}
	e.reply(p, msg.ReplyCtx, e.i18n.Tf(MsgReasoningChanged, target))
}

// The launcher has one owner, one active profile and an in-memory provider.
// Upstream multi-user engines must never restore a user's choice globally.
func (e *Engine) a8ProfileModels(agent Agent, user string) (ModelSwitcher, *ProviderConfig, bool) {
	if len(a8Targets) == 0 || len(e.platforms) > 1 || e.multiWorkspace || a8Targets[0].Label != e.name || a8Targets[0].Agent != a8ProfileKey(agent) || e.disabledCmdsFor(user)["model"] {
		return nil, nil, false
	}
	sw, canSwitch := agent.(ModelSwitcher)
	if canSwitch && len(a8Targets[0].Models) > 0 {
		return sw, &ProviderConfig{Name: "a8", Models: a8Targets[0].Models}, true
	}
	ps, canConfigure := agent.(ProviderSwitcher)
	if !canSwitch || !canConfigure {
		return nil, nil, false
	}
	provider := ps.GetActiveProvider()
	if provider == nil || provider.Name != "a8" || len(provider.Models) == 0 {
		return nil, nil, false
	}
	return sw, provider, true
}

func (e *Engine) a8ApplySessionModel(p Platform, msg *Message, agent Agent, target *Session, initial string) {
	if initial == "" {
		return
	}
	sw, provider, ok := e.a8ProfileModels(agent, msg.UserID)
	if !ok {
		return
	}
	name := initial
	if target != nil {
		target.mu.Lock()
		saved := target.A8.Model
		target.mu.Unlock()
		if saved != "" {
			if slices.ContainsFunc(provider.Models, func(model ModelOption) bool { return model.Name == saved }) {
				name = saved
			} else {
				e.reply(p, msg.ReplyCtx, "此会话曾选的模型已不在配置中，将使用项目默认模型。")
			}
		}
	}
	if sw.GetModel() == name {
		return
	}
	if !slices.ContainsFunc(provider.Models, func(model ModelOption) bool { return model.Name == name }) {
		e.reply(p, msg.ReplyCtx, "未找到配置的默认模型，请从模型菜单重新选择。")
		return
	}
	// true also updates ProviderConfig.Model, which overrides Agent.SetModel
	// in both CLI adapters. The A8 worker's disk-save callbacks are no-ops.
	if _, err := e.switchModelOnAgent(agent, name, true); err != nil || sw.GetModel() != name {
		e.reply(p, msg.ReplyCtx, "模型恢复失败，请检查当前模型后再发送任务。")
	}
}
