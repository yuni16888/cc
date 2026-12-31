package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/chenhg5/cc-connect/internal/a8"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

type vault struct {
	FullProfile           string
	Local                 localSettings
	Token, User, Selected string
	Profiles              []a8.Profile
	Auto                  bool
}
type worker struct {
	release              func()
	cmd                  *exec.Cmd
	input                io.WriteCloser
	done                 chan struct{}
	addr, control, label string
}
type desktop struct {
	sync.Mutex
	root, bin string
	data      vault
	proc      *worker
	local     *localServer
	logMu     sync.Mutex
	logs      []string
	desired   bool
	retry     int
}

func nonce(n int) string { b := make([]byte, n); rand.Read(b); return hex.EncodeToString(b) }
func (d *desktop) record(s string) {
	d.logMu.Lock()
	defer d.logMu.Unlock()
	d.logs = append(d.logs, time.Now().Format("15:04:05")+"  "+s)
	if len(d.logs) > 160 {
		d.logs = d.logs[len(d.logs)-160:]
	}
}
func (d *desktop) profile(id string) (a8.Profile, bool) {
	for _, p := range d.data.Profiles {
		if p.ID == id {
			return p, true
		}
	}
	return a8.Profile{}, false
}
func (d *desktop) persist(v vault) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	b, err = protect(b)
	if err != nil {
		return err
	}
	path := filepath.Join(d.root, "settings.dpapi")
	if err = os.WriteFile(path+".new", b, 0600); err != nil {
		return err
	}
	if err = os.Rename(path+".new", path); err != nil {
		return err
	}
	d.data = v
	return nil
}
func (d *desktop) load() error {
	b, err := os.ReadFile(filepath.Join(d.root, "settings.dpapi"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err = unprotect(b)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, &d.data)
}
func (d *desktop) stop() { d.stopBridge(); d.stopLocal() }
func (d *desktop) stopBridge() {
	d.desired = false
	w := d.proc
	if w == nil {
		return
	}
	d.proc = nil
	w.input.Close()
	select {
	case <-w.done:
	case <-time.After(10 * time.Second):
		w.release()
		w.cmd.Process.Kill()
		<-w.done
	}
	d.record("桥接进程已停止")
}

func (d *desktop) checkWorkspace(dir string) error {
	root, e1 := filepath.EvalSymlinks(d.root)
	project, e2 := filepath.EvalSymlinks(dir)
	if e1 != nil || e2 != nil || overlaps(root, project) || overlaps(dir, d.root) {
		return errors.New("请选择独立的项目文件夹，不能与 A8 数据目录重叠")
	}
	return nil
}
func (d *desktop) start() error {
	if d.proc != nil {
		return nil
	}
	p, ok := d.profile(d.data.Selected)
	if !ok {
		return errors.New("请先保存并绑定配置")
	}
	if err := p.Validate(); err != nil {
		return err
	}
	if !p.HasChannel() {
		return errors.New("请先在聊天平台页面启用连接")
	}
	if !p.TelegramOff && (!a8.CheckToken(d.data.Token) || !a8.CheckUser(d.data.User)) {
		return errors.New("请重新绑定 Telegram")
	}
	if err := d.checkWorkspace(p.Dir); err != nil {
		return err
	}
	binary, err := d.resolve(p)
	if err != nil {
		return err
	}
	var componentVersion string
	if p.UseDesktop || p.Agent == "opencode" {
		if componentVersion, err = d.probeVersion(context.Background(), p, binary); err != nil {
			return err
		}
	}
	dir := filepath.Join(d.root, "workspaces", p.ID)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// This file intentionally contains no secrets, even during execution.
	cfg := fmt.Sprintf(`language = "zh"
data_dir = %q
attachment_send = "on"
[display]
thinking_messages = false
tool_messages = false
[stream_preview]
enabled = true
interval_ms = 1400
[[projects]]
name = "A8"
reset_on_idle_mins = 0
reply_footer = true
[projects.agent]
type = "codex"
[projects.agent.options]
work_dir = "."
[[projects.platforms]]
type = "telegram"
[projects.platforms.options]
token = "unbound"
allow_from = "0"
`, dir)
	path := filepath.Join(dir, "launch.toml")
	if err = os.WriteFile(path, []byte(cfg), 0600); err != nil {
		return err
	}
	x := a8.Envelope{StateDir: dir, Prefix: d.prefix(p.Agent, binary), Active: p, Token: d.data.Token, User: d.data.User, Control: nonce(32), Binary: binary}
	if p.UseDesktop && p.Agent == "dsh" {
		x.Prefix = []string{filepath.Join(filepath.Dir(binary), "resources", "app.asar", bundledDSHScript)}
	}
	if p.Agent == "opencode" {
		match := versionPattern.FindStringSubmatch(componentVersion)
		x.OpenCodeStandalone = len(match) > 1 && match[1] == "2"
	}
	x.FullAllowed = d.data.FullProfile == p.ID
	if d.data.Local.Enabled && !p.TelegramOff {
		if err := d.ensureLocal(); err != nil {
			return err
		}
		defer func() {
			if d.proc == nil {
				d.stopLocal()
			}
		}()
		x.LocalURL, x.LocalDir = d.local.url, d.local.dir
	}
	for _, t := range append([]a8.Profile{p}, d.data.Profiles...) {
		if len(x.Targets) > 0 && (t.TelegramOff || t.ID == p.ID) {
			continue
		}
		if _, err := d.resolve(t); err == nil && t.Validate() == nil && d.checkWorkspace(t.Dir) == nil {
			x.Targets = append(x.Targets, a8.Target{ID: t.ID, Label: t.Label, Dir: t.Dir, Agent: t.Agent})
		}
	}
	cmd := exec.Command(filepath.Join(d.bin, "cc-connect.exe"), "--config", path)
	hidden(cmd)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "A8_WORKER=1", "PATH="+d.bin+string(os.PathListSeparator)+filepath.Dir(binary)+string(os.PathListSeparator)+filepath.Join(filepath.Dir(binary), "..", "codex-path")+string(os.PathListSeparator)+os.Getenv("PATH"))
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	cmd.Stderr = cmd.Stdout
	if err = cmd.Start(); err != nil {
		return err
	}
	release, err := ownLocalProcess(cmd.Process)
	if err != nil {
		pipe.Close()
		cmd.Process.Kill()
		cmd.Wait()
		return errors.New("无法托管 Windows 桥接进程树，已停止")
	}
	w := &worker{release: sync.OnceFunc(release), cmd: cmd, input: pipe, control: x.Control, label: p.Label, done: make(chan struct{})}
	d.proc = w
	d.desired = true
	go d.watch(w, output)
	if err = json.NewEncoder(pipe).Encode(x); err != nil {
		d.stop()
		return err
	}
	d.record("正在启动 " + p.Agent + " · " + p.Label)
	return nil
}
func (d *desktop) watch(w *worker, out io.Reader) {
	start := time.Now()
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 65536), 2<<20)
	prefix := "A8:" + w.control + ":"
	for scanner.Scan() {
		line := scanner.Text()
		// Store only known status phrases. Never relay child stderr, network
		// errors, tool output, user prompts, or the control channel to the UI.
		switch {
		case strings.HasPrefix(line, prefix):
			op, val, _ := strings.Cut(strings.TrimPrefix(line, prefix), ":")
			go d.handleControl(w, op, val)
		case strings.Contains(line, "platform ready"):
			d.record("聊天平台已就绪")
		case strings.Contains(line, "processing message"):
			d.record("开始处理消息")
		case strings.Contains(line, "session spawned"):
			d.record("助手会话已启动")
		case strings.Contains(line, "permission request"):
			d.record("等待手机审批")
		case strings.Contains(line, "level=ERROR"):
			d.record("桥接出现错误，请运行连接检测或查看手机提示")
		case strings.Contains(line, "level=WARN"):
			d.record("桥接发出警告，请检查网络及助手状态")
		}
	}
	if scanner.Err() != nil {
		io.Copy(io.Discard, out)
	}
	w.cmd.Wait()
	w.release()
	close(w.done)
	d.Lock()
	defer d.Unlock()
	if d.proc != w {
		return
	}
	d.proc = nil
	d.stopLocal()
	if !d.desired {
		return
	}
	if time.Since(start) > 2*time.Minute {
		d.retry = 0
	}
	d.retry++
	if d.retry > 5 {
		d.desired = false
		d.record("连续退出，已停止重试，请检查配置")
		return
	}
	d.record("桥接意外退出，将自动重试")
	time.AfterFunc(time.Duration(d.retry*4)*time.Second, func() {
		d.Lock()
		defer d.Unlock()
		if d.desired && d.proc == nil {
			if err := d.start(); err != nil {
				d.record("自动重启失败")
			}
		}
	})
}
func (d *desktop) handleControl(w *worker, op, val string) {
	d.Lock()
	defer d.Unlock()
	if d.proc != w {
		return
	}
	switch op {
	case "addr":
		if h, _, err := net.SplitHostPort(val); err == nil && h == "127.0.0.1" {
			w.addr = val
			d.record("管理接口就绪")
		}
	case "switch":
		if _, ok := d.profile(val); !ok {
			return
		}
		old := d.data
		next := old
		next.Selected = val
		d.stop()
		if d.persist(next) != nil || d.start() != nil {
			d.record("切换失败，正在恢复原配置")
			d.persist(old)
			d.start()
		}
	}
}
func (d *desktop) sessions() any { return d.snapshot(false) }
func (d *desktop) tasks() any    { return d.snapshot(true) }
func (d *desktop) snapshot(tasks bool) any {
	w := d.proc
	if w == nil || w.addr == "" {
		return nil
	}
	path := "/api/v1/projects/" + url.PathEscape(w.label) + "/sessions"
	if tasks {
		path = "/a8/tasks"
	}
	req, err := http.NewRequest("GET", "http://"+w.addr+path, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("Authorization", "Bearer "+w.control)
	r, err := (&http.Client{Timeout: 2 * time.Second, CheckRedirect: noRedirect}).Do(req)
	if err != nil {
		return nil
	}
	defer r.Body.Close()
	if tasks {
		var tasks []object
		json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&tasks)
		return tasks
	}
	var result struct {
		Data struct{ Sessions []map[string]any }
	}
	json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&result)
	for _, s := range result.Data.Sessions {
		delete(s, "last_message")
	}
	return result.Data.Sessions
}
