package main

import (
	"context"
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/chenhg5/cc-connect/internal/a8"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var page []byte

//go:embed channels.js
var channelsJS []byte

type request struct {
	DSHTicket                 string
	APIID, APIHash, ProfileID string
	Channel                   a8.Channel
	Action, Token, User       string
	P                         a8.Profile
	Auto                      bool
}
type pairing struct {
	token, code, user string
	until             time.Time
}

func (d *desktop) panel(addr, secret string) http.Handler {
	var bind pairing
	var installMu sync.Mutex
	var selection dshSelection
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'self' 'unsafe-inline'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		if r.Host != addr {
			http.Error(w, "拒绝访问", 403)
			return
		}
		if r.URL.Path == "/channels.js" && r.Method == "GET" {
			w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
			w.Write(channelsJS)
			return
		}
		if r.URL.Path == "/" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Write(page)
			return
		}
		if r.Method != "POST" || r.URL.Path != "/api" || r.Header.Get("Origin") != "http://"+addr || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-A8")), []byte(secret)) != 1 {
			http.Error(w, "拒绝访问", 403)
			return
		}
		var q request
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&q) != nil {
			http.Error(w, "请求无效", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		var res object
		var err error
		// A path supplied in the browser JSON is never an execution source.
		q.P.DSHDesktopPath = ""
		if q.P.Agent == "dsh" && q.P.UseDesktop && (q.Action == "version" || q.Action == "save" || q.Action == "authStatus" || q.Action == "login") {
			q.P.DSHDesktopPath, err = selection.selected(q.DSHTicket)
			if err != nil {
				_ = json.NewEncoder(w).Encode(object{"error": err.Error()})
				return
			}
		}
		switch q.Action {
		case "dshFolder":
			var folder string
			folder, err = chooseFolder()
			if err != nil {
				err = errors.New("无法打开安装目录选择窗口，请重新检测")
			} else if folder != "" {
				candidate := inspectDSH([]dshCandidate{{filepath.Join(folder, dshDesktopName), "手动选择"}}, bundledDSHTrusted)
				if candidate.Path == "" {
					err = errors.New("请选择直接包含 DeepSeek Harness.exe 的本机安装目录")
				} else if !candidate.usable() {
					err = errors.New(candidate.Issue)
				} else {
					res = object{"dsh": selection.set(candidate)}
				}
			}

		case "bridges":
			available := map[string]bool{}
			for agent := range nativePackages {
				available[agent] = desktopBridge(agent) != ""
			}
			d.Lock()
			var saved []string
			for _, p := range d.data.Profiles {
				if p.UseDesktop && p.Agent == "dsh" && p.DSHDesktopPath != "" {
					if p.ID == d.data.Selected {
						saved = append([]string{p.DSHDesktopPath}, saved...)
					} else {
						saved = append(saved, p.DSHDesktopPath)
					}
				}
			}
			d.Unlock()
			report := selection.set(discoverDSH(saved))
			available["dsh"] = report.usable()
			native := map[string]string{}
			for name, spec := range a8.NativeAdapters {
				if _, e := localAgent(name); e == nil {
					native[name] = spec.Label
				}
			}
			res = object{"dsh": report, "bundled": available, "evidence": d.nativeStatus(r.Context()), "localAgents": native}
		case "otherCommands":
			res = object{"commands": otherCommands()}
		case "authStatus", "login":
			res, err = d.authProfile(q.Action, q.P)
		case "localInstall":
			installMu.Lock()
			err = d.installLocal()
			installMu.Unlock()
		case "install":
			installMu.Lock()
			err = d.install(q.P.Agent)
			installMu.Unlock()
		case "folder":
			var folder string
			folder, err = chooseFolder()
			res = object{"folder": folder}
		case "version":
			var path string
			path, err = d.resolve(q.P)
			if err == nil {
				var version string
				version, err = d.probeVersion(r.Context(), q.P, path)
				res = object{"message": "组件已响应 · " + version}
			}
		default:
			d.Lock()
			res, err = d.action(q, &bind)
			d.Unlock()
		}
		if err != nil {
			res = object{"error": err.Error()}
		}
		if res == nil {
			res = object{"message": "操作完成"}
		}
		json.NewEncoder(w).Encode(res)
	})
}
func (d *desktop) action(q request, b *pairing) (object, error) {
	p := q.P
	p.Label = strings.TrimSpace(p.Label)
	p.Base = strings.TrimRight(strings.TrimSpace(p.Base), "/")
	p = p.ResolveAuth()
	old, exists := d.profile(p.ID)
	if exists && p.Auth != "existing" && p.Key == "" && p.Base == old.Base && p.Auth == old.Auth && p.Agent == old.Agent && p.Protocol == old.Protocol {
		p.Key = old.Key
	}
	token := strings.TrimSpace(q.Token)
	if token == "" {
		token = d.data.Token
	}
	switch q.Action {
	case "localSave", "localForget", "localOn", "localOff", "grantFull", "revokeFull":
		return d.localAction(q)
	case "channels", "channelSave", "channelDelete":
		return d.channels(q)
	case "state":
		profiles := slices.Clone(d.data.Profiles)
		for i := range profiles {
			profiles[i].Key = ""
			profiles[i].DSHDesktopPath = ""
			profiles[i].Channels = nil
		}
		versions, managedVersions, available := object{}, object{}, object{}
		for name, pkg := range nativePackages {
			available[name] = pkg.version
			_, err := d.nativeBinary(name)
			versions[name] = err == nil
			_, managedErr := d.binary(name)
			managedVersions[name] = managedErr == nil
		}
		d.logMu.Lock()
		logs := slices.Clone(d.logs)
		d.logMu.Unlock()
		return object{"local": d.localStatus(), "profiles": profiles, "user": d.data.User, "selected": d.data.Selected, "auto": d.data.Auto, "running": d.proc != nil, "ready": d.proc != nil && d.proc.addr != "", "logs": logs, "versions": versions, "managedVersions": managedVersions,
			"desktopApps": detectDesktopApps(), "installVersions": available}, nil
	case "sessions":
		return object{"sessions": d.sessions()}, nil
	case "tasks":
		return object{"tasks": d.tasks()}, nil
	case "start", "restart":
		if q.Action == "restart" {
			d.stop()
		}
		d.retry = 0
		return nil, d.start()
	case "stop":
		d.stop()
	case "models", "stream", "tools":
		if p.Auth == "existing" {
			return nil, errors.New("请使用助手认证检测，并发送实际任务验证")
		}
		return probe(p, q.Action)
	case "bot":
		if d.data.Local.Enabled {
			return nil, errors.New("请先关闭大文件模式再更换绑定")
		}
		var bot struct{ Username string }
		if err := telegram(token, "getMe", object{}, &bot); err != nil {
			return nil, err
		}
		*b = pairing{token: token, code: "A8-" + nonce(5), until: time.Now().Add(5 * time.Minute)}
		return object{"bot": bot.Username, "code": b.code}, nil
	case "pair":
		if d.proc != nil {
			return nil, errors.New("请先停止现有连接")
		}
		if b.token != token || time.Now().After(b.until) || b.code == "" {
			return nil, errors.New("请重新获取配对码")
		}
		user, err := findUser(token, b.code)
		if err != nil {
			return nil, err
		}
		b.user = user
		b.code = ""
		return object{"user": user}, nil
	case "save":
		p.Channels = old.Channels
		user := d.data.User
		if p.TelegramOff {
			token = d.data.Token
		} else if b.user != "" && b.token == token && time.Now().Before(b.until) && q.User == b.user {
			user = b.user
		} else if token != d.data.Token || user == "" || q.User != user {
			return nil, errors.New("请重新验证手机并在电脑确认绑定")
		}
		if !exists {
			p.ID = nonce(8)
			if len(d.data.Profiles) >= 20 {
				return nil, errors.New("最多 20 套配置")
			}
		}
		if p.Dir != "" {
			p.Dir = filepath.Clean(strings.Trim(strings.TrimSpace(p.Dir), "\""))
		}
		if err := p.Validate(); err != nil {
			return nil, err
		}
		if err := d.checkWorkspace(p.Dir); err != nil {
			return nil, err
		}
		if exists && (p.Agent != old.Agent || p.Dir != old.Dir || p.Label != old.Label) {
			return nil, errors.New("更换目录、名称或助手时请新建配置，以保留旧会话")
		}
		path, err := d.resolve(p)
		if err != nil {
			return nil, err
		}
		// Local credentials are owned by the upstream agent. In particular
		// Codex login status is not an availability test for a custom provider.
		if p.HasChannel() && (p.UseDesktop || p.Agent == "opencode") {
			if _, e := d.probeVersion(context.Background(), p, path); e != nil {
				return nil, e
			}
		}
		v := d.data
		v.Profiles = slices.Clone(v.Profiles)
		if exists {
			for i, t := range v.Profiles {
				if t.ID == p.ID {
					v.Profiles[i] = p
				}
			}
		} else {
			v.Profiles = append(v.Profiles, p)
		}
		if d.data.Local.Enabled && (user != v.User || token != v.Token) {
			return nil, errors.New("请先关闭大文件模式再更换绑定")
		}
		v.FullProfile = ""
		v.Selected = p.ID
		v.User = user
		v.Token = token
		v.Auto = q.Auto
		if err := autoStart(v.Auto); err != nil {
			return nil, errors.New("登录启动设置失败")
		}
		if err := d.persist(v); err != nil {
			autoStart(d.data.Auto)
			return nil, errors.New("Windows 加密保存失败")
		}
		*b = pairing{}
		d.stop()
		d.retry = 0
		if !p.HasChannel() {
			return object{"message": "配置已保存，请到聊天平台页面添加连接"}, nil
		}
		return nil, d.start()
	case "unbind", "clear":
		if d.data.Local.Enabled {
			_, _ = d.disableLocal(false)
		}
		d.stop()
		v := d.data
		v.Profiles = slices.Clone(v.Profiles)
		for i := range v.Profiles {
			v.Profiles[i].TelegramOff = true
		}
		v.Token = ""
		v.FullProfile = ""
		v.Local = localSettings{}
		if err := os.RemoveAll(d.cacheDir()); err != nil {
			return nil, errors.New("无法清理本地 Telegram 缓存，请关闭占用后重试")
		}
		v.User = ""
		v.Auto = false
		*b = pairing{}
		if err := autoStart(false); err != nil {
			return nil, err
		}
		if q.Action == "clear" {
			v = vault{}
		}
		if err := d.persist(v); err != nil {
			return nil, err
		}
		if q.Action == "clear" {
			d.logMu.Lock()
			d.logs = nil
			d.logMu.Unlock()
			return nil, os.RemoveAll(filepath.Join(d.root, "workspaces"))
		}
	case "remove":
		if !exists {
			return nil, errors.New("配置不存在")
		}
		d.stop()
		v := d.data
		if v.FullProfile == p.ID {
			v.FullProfile = ""
		}
		if v.Selected == p.ID {
			v.Selected = ""
		}
		v.Profiles = slices.DeleteFunc(slices.Clone(v.Profiles), func(t a8.Profile) bool { return t.ID == p.ID })
		return nil, d.persist(v)
	default:
		return nil, errors.New("操作无效")
	}
	return nil, nil
}

// Report only a match for the adapter's default command. A matching
// filename alone does not identify, authenticate or execute an agent.
func otherCommands() map[string]bool {
	found := make(map[string]bool)
	for _, cmd := range []string{"agy", "copilot", "agent", "devin", "gemini", "iflow", "kimi", "pi", "qodercli", "tmux"} {
		path, err := exec.LookPath(cmd)
		found[cmd] = err == nil && filepath.IsAbs(path)
	}
	return found
}
