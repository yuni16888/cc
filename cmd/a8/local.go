package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"github.com/chenhg5/cc-connect/internal/a8"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type localSettings struct {
	ID, Hash string
	Enabled  bool
}

func (l localSettings) valid() bool {
	id, e := strconv.ParseInt(l.ID, 10, 32)
	_, h := hex.DecodeString(l.Hash)
	return e == nil && id > 0 && strconv.FormatInt(id, 10) == l.ID && len(l.Hash) == 32 && h == nil
}

type localServer struct {
	cmd      *exec.Cmd
	done     chan struct{}
	release  func()
	url, dir string
}

func (d *desktop) cacheDir() string { return filepath.Join(d.root, "tg-cache") }
func (d *desktop) stopLocal() {
	s := d.local
	if s == nil {
		return
	}
	d.local = nil
	s.release()
	s.cmd.Process.Kill()
	<-s.done
	d.record("本地 Telegram 服务已停止")
}

func overlaps(a, b string) bool {
	for _, p := range [][2]string{{a, b}, {b, a}} {
		if r, e := filepath.Rel(p[0], p[1]); e == nil && filepath.IsLocal(r) {
			return true
		}
	}
	return false
}

func (d *desktop) ensureLocal() error {
	if d.local != nil {
		return nil
	}
	cfg := d.data.Local
	if !cfg.valid() {
		return errors.New("请先在 Telegram 管理中填写 api_id 和 api_hash")
	}
	if !d.hasComponent() {
		return errors.New("请先安装可选组件")
	}
	if e := verifyComponent(d.componentDir()); e != nil {
		return e
	}
	dir := d.cacheDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return errors.New("无法创建 Telegram 本地缓存")
	}
	for _, p := range d.data.Profiles {
		root, e := filepath.EvalSymlinks(p.Dir)
		cache, ce := filepath.EvalSymlinks(d.root)
		if ce != nil || overlaps(p.Dir, d.root) || (e == nil && overlaps(root, cache)) {
			return errors.New("大文件模式要求项目与 A8 数据目录互不包含")
		}
	}
	listener, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return errors.New("无法分配本机端口")
	}
	addr := listener.Addr().String()
	_, port, _ := net.SplitHostPort(addr)
	cmd := exec.Command(filepath.Join(d.componentDir(), "telegram-bot-api.exe"), "--local", "--http-ip-address=127.0.0.1", "--http-port="+port, "--dir="+dir, "--temp-dir="+dir, "--verbosity=0")
	cmd.Dir = dir
	hidden(cmd)
	// This process does not need any of the user's model or development credentials.
	cmd.Env = []string{"TELEGRAM_API_ID=" + cfg.ID, "TELEGRAM_API_HASH=" + cfg.Hash}
	for _, key := range []string{"SYSTEMROOT", "WINDIR", "TEMP", "TMP", "USERPROFILE", "LOCALAPPDATA", "APPDATA", "PROGRAMDATA", "SystemDrive"} {
		if value := os.Getenv(key); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	listener.Close()
	if cmd.Start() != nil {
		return errors.New("本地服务启动失败，请检查 Windows 运行库和组件")
	}
	release, err := ownLocalProcess(cmd.Process)
	if err != nil {
		cmd.Process.Kill()
		cmd.Wait()
		return errors.New("Windows 无法托管组件，已停止")
	}
	s := &localServer{cmd: cmd, url: "http://" + addr, dir: dir, done: make(chan struct{}), release: release}
	d.local = s
	go func() {
		cmd.Wait()
		close(s.done)
		d.Lock()
		defer d.Unlock()
		if d.local == s {
			d.record("本地服务意外退出，正在停止对应桥接")
			d.stopLocal()
			if d.proc != nil {
				d.proc.input.Close()
			}
		}
	}()
	until := time.Now().Add(15 * time.Second)
	for time.Now().Before(until) {
		select {
		case <-s.done:
			d.stopLocal()
			return errors.New("组件异常退出，请检查 VC++ x64 运行库和凭据")
		case <-time.After(150 * time.Millisecond):
		}
		c, err := net.DialTimeout("tcp4", addr, 300*time.Millisecond)
		if err == nil {
			c.Close()
			d.record("本地 Telegram 服务正在监听本机")
			return nil
		}
	}
	d.stopLocal()
	return errors.New("等待本地 Telegram 服务超时")
}

// Keep the token out of command lines, proxy requests, redirects and diagnostics.
func localBot(url, token, method string) bool {
	if !a8.CheckToken(token) {
		return false
	}
	client := http.Client{Timeout: 35 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: noRedirect}
	resp, e := client.Post(url+"/bot"+token+"/"+method, "application/json", strings.NewReader("{}"))
	if e != nil {
		return false
	}
	defer resp.Body.Close()
	var r struct {
		OK     bool
		Result json.RawMessage
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 65536)).Decode(&r) != nil || !r.OK {
		return false
	}
	if method == "logOut" {
		return string(r.Result) == "true"
	}
	var bot struct {
		ID    int64
		IsBot bool `json:"is_bot"`
	}
	return json.Unmarshal(r.Result, &bot) == nil && bot.IsBot && strings.HasPrefix(token, strconv.FormatInt(bot.ID, 10)+":")
}

func (d *desktop) canGrant(p a8.Profile) bool {
	if p.ID == "" || p.Agent != "codex" || p.TelegramOff || !a8.CheckUser(d.data.User) || !a8.CheckToken(d.data.Token) {
		return false
	}
	for _, c := range p.Channels {
		if c.Enabled {
			return false
		}
	}
	return true
}
func (d *desktop) localStatus() object {
	p, _ := d.profile(d.data.Selected)
	return object{"installed": d.hasComponent(), "configured": d.data.Local.valid(), "enabled": d.data.Local.Enabled, "active": d.local != nil, "grantable": d.canGrant(p), "granted": d.canGrant(p) && d.data.FullProfile == p.ID}
}
func (d *desktop) localAction(q request) (object, error) {
	v := d.data
	p, ok := d.profile(v.Selected)
	switch q.Action {
	case "grantFull", "revokeFull":
		if !ok || q.ProfileID != p.ID {
			return nil, errors.New("请刷新并确认当前项目")
		}
		v.FullProfile = ""
		if q.Action == "grantFull" {
			if !d.canGrant(p) {
				return nil, errors.New("请绑定本人，并仅启用 Telegram 和 Codex")
			}
			v.FullProfile = p.ID
		}
		running := d.proc != nil
		if q.Action == "revokeFull" {
			d.stop()
		}
		if err := d.persist(v); err != nil {
			if q.Action == "revokeFull" {
				return nil, errors.New("连接已停止，撤销未保存。请检查磁盘和权限后重试，勿重启")
			}
			return nil, err
		}
		d.stop()
		if running {
			return nil, d.start()
		}
		return nil, nil
	case "localOff":
		return d.disableLocal(true)
	case "localOn":
		if v.Local.Enabled {
			return nil, errors.New("大文件模式已开启")
		}
		if !ok || p.TelegramOff || !a8.CheckToken(v.Token) || !a8.CheckUser(v.User) {
			return nil, errors.New("请先配对并启用 Telegram")
		}
		if e := d.ensureLocal(); e != nil {
			return nil, e
		}
		wasRunning := d.proc != nil
		d.stopBridge()
		var loggedOut bool
		if telegram(v.Token, "logOut", object{}, &loggedOut) != nil || !loggedOut {
			d.stopLocal()
			if wasRunning {
				_ = d.start()
			}
			return nil, errors.New("云端退出未确认，保留标准模式。请检查网络，若已退出需等待约 10 分钟")
		}
		v.Local.Enabled = true
		if !localBot(d.local.url, v.Token, "getMe") || d.persist(v) != nil {
			localBot(d.local.url, v.Token, "logOut")
			d.stopLocal()
			return nil, errors.New("未能验证或保存本地连接。组件已停止，请检查凭据与网络，约 10 分钟后再启动标准模式")
		}
		if e := d.start(); e != nil {
			d.stopLocal()
			return nil, e
		}
		return object{"message": "本地机器人身份已验证，正在启动桥接"}, nil
	case "localSave", "localForget":
		if v.Local.Enabled {
			return nil, errors.New("请先关闭大文件模式")
		}
		v.Local = localSettings{}
		if q.Action == "localSave" {
			v.Local = localSettings{ID: strings.TrimSpace(q.APIID), Hash: strings.TrimSpace(q.APIHash)}
			if !v.Local.valid() {
				return nil, errors.New("请输入正整数 api_id 和 32 位十六进制 api_hash")
			}
		} else if os.RemoveAll(d.cacheDir()) != nil {
			return nil, errors.New("缓存清理失败，请关闭文件占用后重试")
		}
		return nil, d.persist(v)
	}
	return nil, errors.New("不支持的操作")
}
func (d *desktop) disableLocal(restart bool) (object, error) {
	if !d.data.Local.Enabled {
		d.stopLocal()
		return nil, nil
	}
	running := d.proc != nil
	d.stopBridge()
	ok := d.ensureLocal() == nil && localBot(d.local.url, d.data.Token, "logOut")
	d.stopLocal()
	v := d.data
	v.Local.Enabled = false
	if d.persist(v) != nil {
		return nil, errors.New("本地服务已停止，关闭设置未能写入。请重试，勿重启")
	}
	msg := "本地服务已停止。Telegram 切换回标准模式可能需要约 10 分钟"
	if !ok {
		msg += "。未确认本地退出，请稍后检查收发"
	}
	if restart && running {
		if err := d.start(); err != nil {
			return nil, err
		}
	}
	return object{"message": msg}, nil
}
