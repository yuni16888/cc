package main

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/chenhg5/cc-connect/internal/a8"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Only fixed CLI commands are exposed. Status text may contain credentials,
// account identifiers or local paths and never leaves this module.
type authResult struct {
	message  string
	canLogin bool
}

var (
	authANSI        = regexp.MustCompile("\x1b\\[[0-9;]*m")
	authCount       = regexp.MustCompile(`(?mi)^[[:space:]└│]*([0-9]+) credentials?[[:space:]]*$`)
	authEnvironment = regexp.MustCompile(`(?mi)^[[:space:]└│]*[1-9][0-9]* environment variables?[[:space:]]*$`)
	authBusy        sync.Map
)

func authSummary(agent string, code int, raw string) authResult {
	if agent == "claudecode" {
		var v struct {
			LoggedIn   *bool
			AuthMethod string
		}
		if json.Unmarshal([]byte(raw), &v) == nil && v.LoggedIn != nil {
			if code == 0 && *v.LoggedIn {
				return authResult{message: "Claude Code 已检测到登录或 API 凭据。未验证额度。"}
			}
			if code == 1 && !*v.LoggedIn && v.AuthMethod == "none" {
				return authResult{"Claude Code 未登录，可以在本机启动官方登录。", true}
			}
		}
		return authResult{message: "Claude Code 未返回可确认的登录状态，未修改现有配置。"}
	}
	text := strings.ToLower(strings.TrimSpace(authANSI.ReplaceAllString(raw, "")))
	if agent == "codex" {
		if code == 1 && text == "not logged in" {
			return authResult{"未检测到 Codex 官方登录。使用 CC Switch 或自定义供应商时仍可继续，实际可用性以助手回复为准。", true}
		}
		if code == 0 {
			switch {
			case strings.HasPrefix(text, "logged in using an api key"), strings.HasPrefix(text, "logged in with an api key"):
				return authResult{message: "Codex CLI 已配置 API Key。未验证可用性。"}
			case strings.HasPrefix(text, "logged in using chatgpt"), strings.HasPrefix(text, "logged in with chatgpt"):
				return authResult{message: "Codex CLI 报告已通过 ChatGPT 登录。未验证订阅或额度。"}
			case strings.HasPrefix(text, "logged in"):
				return authResult{message: "Codex CLI 报告已有登录信息。未验证账号或额度。"}
			}
		}
	}
	if agent == "opencode" && code == 0 {
		if authEnvironment.MatchString(text) {
			return authResult{message: "OpenCode 检测到环境变量凭据。未验证模型或额度。"}
		}
		matches := authCount.FindAllStringSubmatch(text, -1)
		if len(matches) == 1 {
			if matches[0][1] == "0" {
				return authResult{"OpenCode 未列出已保存凭据。项目或环境仍可能提供其他配置。", true}
			}
			return authResult{message: "OpenCode 已列出供应商凭据。未验证具体账号、模型或额度。"}
		}
	}
	return authResult{message: "无法确认本机认证状态。请检查助手版本或在电脑终端核实。"}
}

func (d *desktop) authAction(action, agent string) (object, error) {
	return d.authProfile(action, a8.Profile{Agent: agent})
}
func (d *desktop) authProfile(action string, p a8.Profile) (object, error) {
	agent := p.Agent
	if _, ok := nativePackages[agent]; !ok {
		return nil, errors.New("请在原助手管理认证")
	}
	if action != "login" && action != "authStatus" {
		return nil, errors.New("不支持的认证操作")
	}
	path, err := d.resolve(p)
	if err != nil {
		return nil, err
	}
	if p.UseDesktop {
		if _, e := d.probeVersion(context.Background(), p, path); e != nil {
			return nil, e
		}
	}
	if agent == "dsh" {
		if action == "login" {
			return nil, errors.New("请在本机配置 DeepSeek Harness 的 ACP 凭据，或选择官方 API Key")
		}
		msg := "未发现 DEEPSEEK_API_KEY 环境变量。助手仍可使用原有 ACP 配置，请在本机核对或选择官方 API Key。"
		if os.Getenv("DEEPSEEK_API_KEY") != "" {
			msg = "已发现 DeepSeek API 环境变量，未验证有效性。ACP 可能优先使用本机已存凭据。"
		}
		return object{"message": msg}, nil
	}
	if _, busy := authBusy.LoadOrStore(agent, true); busy {
		return nil, errors.New("该助手正在检测或登录，请在电脑完成操作后再试")
	}
	release := true
	defer func() {
		if release {
			authBusy.Delete(agent)
		}
	}()
	status, login := []string{"login", "status"}, []string{"login"}
	if agent == "claudecode" {
		status = []string{"auth", "status", "--json"}
		login = []string{"auth", "login"}
	} else if agent == "opencode" {
		status = []string{"auth", "list"}
		login = []string{"auth", "login"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, path, status...)
	cmd.Dir = d.root
	cmd.WaitDelay = time.Second
	hidden(cmd)
	result, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return nil, errors.New("检测超时，未更改认证。请稍后重试")
	}
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			return nil, errors.New("无法运行助手认证检测，请检查安装")
		}
		code = exit.ExitCode()
	}
	state := authSummary(agent, code, string(result))
	clear(result)
	if action == "authStatus" {
		return object{"message": state.message, "needsLogin": state.canLogin}, nil
	}
	if !state.canLogin {
		return object{"message": state.message + " 为避免覆盖现有配置，未启动登录。"}, nil
	}
	if err := startOfficialLogin(path, d.root, login, func() { authBusy.Delete(agent) }); err != nil {
		return nil, err
	}
	release = false
	return object{"message": "已打开官方登录窗口。请在电脑完成授权后重新检测。请勿向机器人发送授权码或密钥。"}, nil
}
