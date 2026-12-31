package main

import (
	"context"
	_ "embed"
	"errors"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/energye/systray"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed app.ico
var appIcon []byte

func dpapi(b []byte, seal bool) ([]byte, error) {
	if len(b) == 0 {
		return nil, errors.New("配置为空")
	}
	in := windows.DataBlob{Size: uint32(len(b)), Data: &b[0]}
	var out windows.DataBlob
	var err error
	if seal {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, 1, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, 1, &out)
	}
	if err != nil {
		return nil, err
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return slices.Clone(unsafe.Slice(out.Data, out.Size)), nil
}
func protect(b []byte) ([]byte, error)   { return dpapi(b, true) }
func unprotect(b []byte) ([]byte, error) { return dpapi(b, false) }
func hidden(c *exec.Cmd)                 { c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }
func autoStart(on bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Run`, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !on {
		err = k.DeleteValue("A8AI")
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return k.SetStringValue("A8AI", `"`+exe+`" --background`)
}
func chooseFolder() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-STA", "-Command", `[Console]::OutputEncoding=[Text.Encoding]::UTF8; Add-Type -AssemblyName System.Windows.Forms; $d=New-Object System.Windows.Forms.FolderBrowserDialog; if($d.ShowDialog() -eq 'OK'){$d.SelectedPath}`)
	hidden(cmd)
	b, err := cmd.Output()
	if err != nil {
		return "", errors.New("无法打开目录选择，请直接粘贴项目路径")
	}
	return strings.TrimSpace(string(b)), nil
}
func popup(s string) {
	windows.MessageBox(0, windows.StringToUTF16Ptr(s), windows.StringToUTF16Ptr("A8 AI"), 0x10)
}
func main() {
	quitName := windows.StringToUTF16Ptr(`Local\A8AI.Quit`)
	if slices.Contains(os.Args, "--quit") {
		h, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE|windows.SYNCHRONIZE, false, quitName)
		if err == nil {
			windows.SetEvent(h)
			windows.CloseHandle(h)
			for i := 0; i < 80; i++ {
				time.Sleep(200 * time.Millisecond)
				a, err := windows.OpenEvent(windows.SYNCHRONIZE, false, quitName)
				if err != nil {
					return
				}
				windows.CloseHandle(a)
			}
		}
		return
	}
	show, err := windows.CreateEvent(nil, 0, 0, windows.StringToUTF16Ptr(`Local\A8AI.Show`))
	if err == windows.ERROR_ALREADY_EXISTS {
		windows.SetEvent(show)
		return
	}
	if err != nil {
		popup("无法创建应用事件")
		return
	}
	defer windows.CloseHandle(show)
	quit, err := windows.CreateEvent(nil, 0, 0, quitName)
	if err != nil {
		return
	}
	defer windows.CloseHandle(quit)
	exe, _ := os.Executable()
	base, err := os.UserCacheDir()
	if err != nil {
		popup("找不到本机用户目录")
		return
	}
	d := &desktop{root: filepath.Join(base, "A8AI"), bin: filepath.Dir(exe)}
	if os.MkdirAll(d.root, 0700) != nil || d.load() != nil {
		popup("无法打开本机数据。请使用原 Windows 用户，检查 %LOCALAPPDATA%\\A8AI 下的配置与权限。")
		return
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		popup("无法启动本机管理端")
		return
	}
	token := nonce(32)
	addr := l.Addr().String()
	server := &http.Server{Handler: d.panel(addr, token), ReadHeaderTimeout: 6 * time.Second, IdleTimeout: 25 * time.Second}
	go server.Serve(l)
	open := func() {
		link := "http://" + addr + "/#" + token
		for _, key := range []string{"ProgramFiles(x86)", "ProgramFiles", "LOCALAPPDATA"} {
			edge := filepath.Join(os.Getenv(key), "Microsoft", "Edge", "Application", "msedge.exe")
			if filepath.IsAbs(edge) && exec.Command(edge, "--app="+link).Start() == nil {
				return
			}
		}
		if exec.Command(filepath.Join(os.Getenv("SystemRoot"), "System32", "rundll32.exe"), "url.dll,FileProtocolHandler", link).Start() != nil {
			popup("无法打开本机窗口。请安装 Edge 或设置默认浏览器。")
		}
	}
	start := func() {
		d.Lock()
		defer d.Unlock()
		d.retry = 0
		if err := d.start(); err != nil {
			d.record("启动失败，请检查助手与配置")
		}
	}
	stop := func() { d.Lock(); defer d.Unlock(); d.stop() }
	systray.Run(func() {
		systray.SetIcon(appIcon)
		systray.SetTooltip("A8 AI · 本地助手")
		systray.SetOnClick(func(systray.IMenu) { open() })
		systray.SetOnRClick(func(m systray.IMenu) { m.ShowMenu() })
		systray.AddMenuItem("打开控制台", "").Click(open)
		systray.AddMenuItem("启动连接", "").Click(func() { go start() })
		systray.AddMenuItem("停止连接", "").Click(func() { go stop() })
		systray.AddSeparator()
		systray.AddMenuItem("退出 A8 AI", "").Click(systray.Quit)
		go func() {
			for {
				if _, err := windows.WaitForSingleObject(show, windows.INFINITE); err != nil {
					return
				}
				open()
			}
		}()
		go func() { windows.WaitForSingleObject(quit, windows.INFINITE); systray.Quit() }()
		if d.data.Selected != "" {
			start()
		}
		if !slices.Contains(os.Args, "--background") {
			open()
		}
	}, func() {})
	server.Close()
	stop()
}
