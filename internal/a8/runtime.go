// Package a8 defines the one-way startup envelope. Only the launcher has
// access to the complete DPAPI vault. The worker receives the active key.
package a8

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/chenhg5/cc-connect/config"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Profile struct {
	KeepCodexOpen, KeepDSHOpen                                bool
	DSHDesktopPath                                            string
	NativeFirst                                               bool
	UseDesktop                                                bool
	Auth                                                      string
	Channels                                                  []Channel
	TelegramOff                                               bool
	ID, Label, Agent, Dir, Protocol, Base, Key, Model, Models string
	InputRate, OutputRate, Alert                              float64
	Silent                                                    bool
}
type Target struct{ ID, Label, Agent, Dir string }
type Envelope struct {
	OpenCodeStandalone           bool
	Prefix                       []string
	StateDir                     string
	LocalURL, LocalDir           string
	FullAllowed                  bool
	Active                       Profile
	Token, User, Control, Binary string
	Targets                      []Target
}

var safeLabel = regexp.MustCompile(`^[\p{Han}A-Za-z0-9 _-]{1,32}$`)
var safeID = regexp.MustCompile("^[0-9a-f]{16}$")
var safeName = regexp.MustCompile("^[a-zA-Z0-9_./:@+-]{1,160}$")
var safeUser = regexp.MustCompile("^[1-9][0-9]{0,17}$")
var safeToken = regexp.MustCompile("^[0-9]{5,20}:[a-zA-Z0-9_-]{20,120}$")

func CheckUser(user string) bool   { return safeUser.MatchString(user) }
func CheckToken(token string) bool { return safeToken.MatchString(token) }
func (p Profile) ResolveAuth() Profile {
	if p.Agent == "claudecode" && (p.Auth == "custom" || p.Auth == "") && p.Base != "" {
		p.Base = strings.TrimRight(p.Base, "/")
		if !strings.HasSuffix(p.Base, "/v1") {
			p.Base += "/v1"
		}
	}
	switch p.Auth {
	case "existing":
		p.Base = ""
		p.Key = ""
		p.Models = ""
	case "official":
		p.Base = "https://api.openai.com/v1"
		if p.Agent == "dsh" {
			p.Base = "https://api.deepseek.com"
		} else if p.Agent == "claudecode" || p.Protocol == "messages" {
			p.Base = "https://api.anthropic.com/v1"
		}
	}
	return p
}
func (p Profile) ValidateAPI() error {
	if p.Auth != "" && p.Auth != "custom" && p.Auth != "official" && p.Auth != "existing" {
		return errors.New("不支持的认证方式")
	}
	p = p.ResolveAuth()
	if p.UseDesktop && (p.Auth != "existing" || p.Agent == "claudecode") {
		return errors.New("桌面组件只支持已有环境，其他认证方式请选择独立组件")
	}
	if _, ok := NativeAdapters[p.Agent]; ok {
		if p.Auth != "existing" || p.UseDesktop {
			return errors.New("此助手仅支持使用本机原有配置")
		}
		return nil
	}
	switch p.Agent {
	case "codex", "opencode", "dsh", "claudecode":
	default:
		return errors.New("请选择已支持的助手")
	}
	if p.Auth == "existing" {
		return nil
	}
	if p.Agent == "claudecode" && p.Protocol != "messages" {
		return errors.New("Claude Code 需要 Anthropic Messages 接口")
	}
	if p.Agent == "dsh" && p.Protocol != "chat" {
		return errors.New("DeepSeek Harness 使用 Chat Completions 接口")
	}
	if p.Agent == "codex" && p.Protocol != "responses" {
		return errors.New("Codex 需要 Responses 接口")
	}
	if p.Agent == "opencode" && p.Protocol != "chat" && p.Protocol != "messages" {
		return errors.New("OpenCode 配置请选择 Chat Completions 或 Anthropic Messages")
	}
	u, err := url.Parse(p.Base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(p.Base, "\"\r\n$\\") || !(u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return errors.New("请输入 HTTPS 接口根地址，不含密钥、查询参数或片段。本机可用 http://127.0.0.1")
	}
	if strings.TrimSpace(p.Key) == "" || strings.ContainsAny(p.Key, "\r\n\x00") {
		return errors.New("请填写 API Key")
	}
	return nil
}
func (p Profile) Validate() error {
	if err := p.ValidateAPI(); err != nil {
		return err
	}
	if p.InputRate < 0 || p.OutputRate < 0 || p.Alert < 0 || p.InputRate > 1e9 || p.OutputRate > 1e9 || p.Alert > 1e9 {
		return errors.New("价格与提醒金额应为有效非负数")
	}
	if !safeID.MatchString(p.ID) || strings.TrimSpace(p.Label) == "" || !safeLabel.MatchString(p.Label) || !filepath.IsLocal(p.Label) || strings.ContainsAny(p.Label+p.Dir, "\n\r$") {
		return errors.New("请检查配置名称和目录")
	}
	if !filepath.IsAbs(p.Dir) || filepath.Dir(filepath.Clean(p.Dir)) == filepath.Clean(p.Dir) {
		return errors.New("请选择项目子目录，不能授权整个磁盘")
	}
	if info, err := os.Stat(p.Dir); err != nil || !info.IsDir() {
		return errors.New("项目目录不存在或不可读取")
	}
	if (!(p.Auth == "existing" && p.Model == "") && !safeName.MatchString(p.Model)) || len(p.Models) > 8192 {
		return errors.New("请检查模型 ID 或缩短模型列表")
	}
	for _, m := range p.Options() {
		if !safeName.MatchString(m.Model) {
			return errors.New("模型列表格式错误，每行填写 模型ID=别名")
		}
	}
	return nil
}
func (p Profile) Options() []config.ProviderModelConfig {
	var out []config.ProviderModelConfig
	seen := map[string]bool{}
	for _, line := range strings.Split(p.Models+"\n"+p.Model, "\n") {
		name, alias, _ := strings.Cut(strings.TrimSpace(line), "=")
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		if p.Agent == "opencode" {
			name = "a8/" + name
		}
		out = append(out, config.ProviderModelConfig{Model: name, Alias: strings.TrimSpace(alias)})
	}
	return out
}
func (x Envelope) Apply(c *config.Config) error {
	p := x.Active.ResolveAuth()
	if err := p.Validate(); err != nil {
		return err
	}
	if len(c.Projects) != 1 || len(x.Control) < 32 || !filepath.IsAbs(x.Binary) {
		return errors.New("无效本机启动参数")
	}
	project := &c.Projects[0]
	project.Name = p.Label
	project.DisabledCommands = []string{"dir", "cd", "workspace", "shell", "config", "mode", "upgrade", "restart", "provider", "cron", "timer", "web", "admin", "reload", "show", "exec", "send", "setup", "alias", "commands", "bind", "allow", "heartbeat"}
	platforms, err := x.PlatformConfigs()
	if err != nil {
		return err
	}
	project.Platforms = platforms
	if !p.TelegramOff {
		tg := platforms[0].Options
		// Managed Codex configurations share the native catalog across endpoints.
		// Only opt into automatic selection in the existing desktop environment.
		tg["a8_recent"] = len(platforms) == 1 && (p.Agent == "dsh" || p.Agent == "codex" && p.Auth == "existing")
		tg["a8_full_allowed"] = x.FullAllowed && p.Agent == "codex" && len(platforms) == 1
		if x.LocalURL != "" {
			tg["a8_local_url"] = x.LocalURL
			tg["a8_local_dir"] = x.LocalDir
			tg["a8_project_dir"] = p.Dir
		}
	}
	opts := map[string]any{"work_dir": p.Dir, "model": p.Model, "a8": true, "provider": "a8"}
	models := p.Options()
	agentType := p.Agent
	if spec, ok := NativeAdapters[p.Agent]; ok {
		if strings.EqualFold(filepath.Base(x.Binary), "node.exe") {
			entry, ok := NativeNodeEntries[p.Agent]
			if !ok || len(x.Prefix) != 1 || !filepath.IsAbs(x.Prefix[0]) ||
				!strings.HasSuffix(filepath.ToSlash(filepath.Clean(x.Prefix[0])), "/node_modules/"+entry) {
				return errors.New("缺少有效的本机助手入口")
			}
		} else if len(x.Prefix) != 0 {
			return errors.New("本机助手启动参数无效")
		}
		delete(opts, "provider")
		opts["cmd"] = append([]string{x.Binary}, x.Prefix...)
		opts["mode"] = spec.Mode
	} else if p.Agent == "dsh" || p.Agent == "claudecode" {
		delete(opts, "provider")
		if p.Agent == "dsh" {
			agentType = "acp"
			if len(x.Prefix) > 1 || (len(x.Prefix) == 1 && (!filepath.IsAbs(x.Prefix[0]) || strings.ContainsAny(x.Prefix[0], "\r\n\x00"))) {
				return errors.New("DSH 启动路径无效")
			}
			if err := configureDSH(x, p, opts); err != nil {
				return err
			}
		} else if err := configureClaude(x, p, opts); err != nil {
			return err
		}
	} else if p.Auth == "existing" {
		delete(opts, "provider")
		opts["cmd"] = []string{x.Binary}
		if p.Agent == "codex" {
			opts["mode"] = "suggest"
			opts["backend"] = "app_server"
		} else {
			opts["mode"] = "default"
			content, err := nativeOpenCodeConfig(os.Getenv("OPENCODE_CONFIG_CONTENT"))
			if err != nil {
				return err
			}
			opts["env"] = map[string]string{"OPENCODE_CONFIG_CONTENT": content}
		}
	} else if p.Agent == "codex" {
		opts["mode"] = "suggest"
		opts["backend"] = "app_server"
		opts["cmd"] = []string{x.Binary, "-c", fmt.Sprintf("model_providers.a8={ name=\"A8\", base_url=%q, env_key=\"A8_RELAY_KEY\", wire_api=\"responses\" }", strings.TrimRight(p.Base, "/")), "-c", "model_provider=\"a8\""}
		opts["env"] = map[string]string{"A8_RELAY_KEY": p.Key}
	} else {
		opts["cmd"] = []string{x.Binary}
		opts["mode"] = "default"
		opts["model"] = "a8/" + p.Model
		npm := "@ai-sdk/openai-compatible"
		if p.Protocol == "messages" {
			npm = "@ai-sdk/anthropic"
		}
		catalog := map[string]any{}
		for _, m := range models {
			id := strings.TrimPrefix(m.Model, "a8/")
			catalog[id] = map[string]string{"name": id}
		}
		provider := map[string]any{"npm": npm, "name": "A8", "options": map[string]string{"baseURL": strings.TrimRight(p.Base, "/"), "apiKey": "{env:A8_RELAY_KEY}"}, "models": catalog}
		value, _ := json.Marshal(map[string]any{"provider": map[string]any{"a8": provider}, "permission": map[string]string{"external_directory": "deny", "bash": "ask", "edit": "ask", "webfetch": "ask"}})
		opts["env"] = map[string]string{"A8_RELAY_KEY": p.Key, "OPENCODE_CONFIG_CONTENT": string(value)}
	}
	if p.Agent == "opencode" && x.OpenCodeStandalone {
		// Keep this profile's provider and permission settings isolated from
		// any service already running on behalf of the desktop application.
		opts["cmd"] = []string{x.Binary, "--standalone"}
	}
	// No APIKey or BaseURL in the provider. In particular, do not trigger
	// codex.ensureCodexAuth, which mutates the user's native credentials.
	if p.Agent == "codex" && p.KeepCodexOpen {
		opts["a8_keep_codex"] = true
	}
	project.Agent = config.AgentConfig{Type: agentType, Options: opts, Providers: []config.ProviderConfig{{Name: "a8", Models: models}}}
	if p.Auth == "existing" || p.Agent == "dsh" || p.Agent == "claudecode" {
		project.Agent.Providers = nil
	}
	on := true
	c.Management = config.ManagementConfig{Enabled: &on, Token: x.Control}
	return nil
}

// Keep existing inline providers and project settings for native login.
// Leave the parent's environment untouched. Never promote a denial to ask.
func nativeOpenCodeConfig(raw string) (string, error) {
	cfg := map[string]any{}
	invalid := errors.New("无法合并 OpenCode 现有环境配置，请检查 OPENCODE_CONFIG_CONTENT 的 JSON 与权限格式。未修改现有配置")
	if strings.TrimSpace(raw) != "" && (json.Unmarshal([]byte(raw), &cfg) != nil || cfg == nil) {
		return "", invalid
	}
	perm := map[string]any{}
	switch p := cfg["permission"].(type) {
	case nil:
	case string:
		perm["*"] = p
	case map[string]any:
		perm = p
	default:
		return "", invalid
	}
	for _, tool := range []string{"bash", "edit", "webfetch"} {
		rule, ok := perm[tool]
		if !ok {
			rule = perm["*"]
		}
		switch rule {
		case nil, "allow", "ask":
			perm[tool] = "ask"
		default:
			perm[tool] = "deny"
		}
	}
	perm["external_directory"] = "deny"
	cfg["permission"] = perm
	encoded, err := json.Marshal(cfg)
	return string(encoded), err
}
