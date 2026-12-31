package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// A8Profile is deliberately credential-free. The launcher supplies only
// locally approved destinations, before starting the single polling engine.
type A8Profile struct {
	Label, Agent, Dir, ID string
	Models                []ModelOption
}

var a8Targets []A8Profile
var a8Select func(string)
var a8ProfileEpoch string
var a8SwitchPending atomic.Bool

// Keep the adapter registration and persisted IDs stable. Only user-facing
// text uses friendly names. ACP is shared by many agents.
func A8AssistantName(name string) string {
	switch name {
	case "codex":
		return "GPT · Codex"
	case "dsh":
		return "DS · DeepSeek Harness"
	case "claudecode":
		return "CC · Claude Code"
	case "opencode":
		return "OpenCode"
	}
	return name
}

func a8ProfileKey(a Agent) string {
	if cli, ok := a.(interface{ A8ProfileID() string }); ok {
		return cli.A8ProfileID()
	}
	return a.Name()
}
func a8Assistant(a Agent) string { return A8AssistantName(a8ProfileKey(a)) }

func ConfigureA8Profiles(items []A8Profile, selectProfile func(string)) {
	a8Targets, a8Select = items, selectProfile
	a8ProfileEpoch = a8Nonce()
	a8SwitchPending.Store(false)
}

func (e *Engine) a8Profiles(p Platform, msg *Message) bool {
	text := strings.TrimSpace(msg.Content)
	assistants := text == "🤖切换助手" || text == "/a8p agents"
	if !assistants && text != "📁项目管理" && !strings.HasPrefix(text, "/a8p ") {
		return false
	}
	if len(a8Targets) == 0 {
		e.reply(p, msg.ReplyCtx, "未连接本机管理程序。请通过 A8 AI 启动并授权项目。")
		return true
	}
	active := a8Targets[0]
	title := "项目管理"
	if assistants {
		title = "切换助手"
	}
	body := fmt.Sprintf("A8 AI · %s\n当前 %s · %s\n%s\n\n可在电脑端添加项目、助手或中转站组合。", title, active.Label, A8AssistantName(active.Agent), active.Dir)
	var rows [][]ButtonOption
	switch {
	case strings.HasPrefix(text, "/a8p use "):
		parts := strings.Fields(strings.TrimPrefix(text, "/a8p use "))
		src, ok := p.(a8PrivateSource)
		if !ok || !src.A8PrivateUpdate(msg.ReplyCtx, true) || src.A8OwnerID() != msg.UserID || !strings.HasPrefix(msg.MessageID, "cb:") || len(parts) != 2 || parts[0] != a8ProfileEpoch || a8Select == nil {
			e.replyWithButtons(p, msg.ReplyCtx, "切换按钮已失效，请重新选择。", [][]ButtonOption{{{"切换助手", "cmd:/a8p agents"}, {"项目管理", "cmd:/a8p projects"}}})
			return true
		}
		id := parts[1]
		for _, item := range a8Targets[1:] {
			if id != item.ID {
				continue
			}
			for _, s := range e.sessions.AllSessions() {
				if s.Busy() {
					e.reply(p, msg.ReplyCtx, "仍有任务运行。请等待完成或先停止，再切换。")
					return true
				}
			}
			if !a8SwitchPending.CompareAndSwap(false, true) {
				e.reply(p, msg.ReplyCtx, "正在切换助手，请稍候。")
				return true
			}
			e.a8Revoke(msg.SessionKey)
			e.sessions.Save()
			e.reply(p, msg.ReplyCtx, "正在切换至 "+item.Label+" · "+A8AssistantName(item.Agent)+"，就绪后点首页核对项目和助手。")
			a8Select(id)
			return true
		}
		body = "配置已变动，请刷新。"
	case text == "/a8p files":
		body = "项目根目录\n"
		files, err := os.ReadDir(active.Dir)
		if err != nil {
			body += "无法读取目录"
		}
		for i, f := range files {
			if i >= 60 {
				body += "… 仅显示前 60 项"
				break
			}
			if f.IsDir() {
				body += "📁 "
			}
			body += truncateRunes(f.Name(), 40) + "\n"
		}
	case text == "/a8p git" || text == "/a8p diff":
		args := []string{"--no-optional-locks", "status", "--short", "--branch"}
		if text == "/a8p diff" {
			args = []string{"diff", "--no-ext-diff", "--no-textconv", "--stat", "HEAD"}
		}
		ctx, cancel := context.WithTimeout(e.ctx, 5*time.Second)
		defer cancel()
		c := exec.CommandContext(ctx, "git", args...)
		c.Dir = active.Dir
		out, err := c.Output()
		body = "Git · " + active.Label + "\n" + truncateRunes(string(out), 1600)
		if err != nil {
			body = "无法读取 Git 信息，请检查 Git 安装及项目仓库。"
		} else if len(out) == 0 {
			body += "无已跟踪文件变更"
		}
	default:
		if !assistants {
			rows = append(rows, []ButtonOption{{"根目录", "cmd:/a8p files"}, {"Git 状态", "cmd:/a8p git"}, {"变更统计", "cmd:/a8p diff"}})
		}
		count := 0
		for _, t := range a8Targets[1:] {
			if assistants && !strings.EqualFold(t.Dir, active.Dir) {
				continue
			}
			count++
			rows = append(rows, []ButtonOption{{strconv.Itoa(count) + " · " + A8AssistantName(t.Agent) + " / " + t.Label, "cmd:/a8p use " + a8ProfileEpoch + " " + t.ID}})
		}
		if count == 0 {
			body += "\n暂无其他已授权选项。"
			if assistants {
				body += "\n在电脑「助手管理」点「同目录添加助手」，保存后即可切换。"
			}
		}
	}
	if assistants {
		body += "\n切换会重启桥接，各配置独立保存会话。"
		rows = append(rows, []ButtonOption{{"刷新助手", "cmd:/a8p agents"}, {"返回更多", "cmd:/a8 more"}, {"首页", "cmd:/a8"}})
	} else {
		rows = append(rows, []ButtonOption{{"刷新项目", "cmd:/a8p projects"}, {"返回首页", "cmd:/a8"}})
	}
	e.replyWithButtons(p, msg.ReplyCtx, body, rows)
	return true
}
