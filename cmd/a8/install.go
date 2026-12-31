package main

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha512"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Pin both npm release and SRI digest. Updates require a deliberate review
// of the signed-off package layout, not a network lookup at install time.
type nativePackage struct{ version, archive, digest, exe string }

var nativePackages = map[string]nativePackage{
	"claudecode": {"2.1.358", "@anthropic-ai/claude-code-win32-x64/-/claude-code-win32-x64-2.1.358.tgz",
		"b9yS5gEnQTGbNsu3FIhbqlgQ9g7Yplc9VCZWuOHR2Y4Wc996iZ/u8+3BE8W2IkPGn0+iqnaX/7gQ+NZbL3OHGA==", "claude.exe"},
	"dsh": {"0.4.0-rc.2", "@deepseek-ai/dsh/-/dsh-0.4.0-rc.2.tgz",
		"n5YMXGD3N7V6EtogLmrHo7zGZvLMU6NbLnDn5yFBEaZAyGocSGbWIiLa/Yr0mksP9BAbniGJtEMszHIwIQPNyg==", "node.exe"},
	"codex": {"0.180.0", "@openai/codex/-/codex-0.180.0-win32-x64.tgz",
		"d2lvL89PG2IqUOoF66EeGOUP9swhXcXDrjcEUqf0oEwa6jUWbGGpi6pnZWugr4UsqsHNcPgMlA5JnHINRH6g0Q==",
		"vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
	"opencode": {"1.19.6", "opencode-windows-x64/-/opencode-windows-x64-1.19.6.tgz",
		"qCh34hNhX4yaNmOfXZXjxbai5Y/HXgTgWKaTk/5TfDEAs+0QWr9OFiebJU/J3tvZnCLktjsEMAXJsoYwKI2mxg==",
		"bin/opencode.exe"},
}

func nativeDir(root, agent string, p nativePackage) string {
	return filepath.Join(root, "agents", agent+"-"+p.version)
}
func (d *desktop) binary(agent string) (string, error) {
	p, ok := nativePackages[agent]
	if !ok {
		return "", errors.New("不支持的助手")
	}
	name := agent + ".exe"
	if agent == "claudecode" {
		name = "claude.exe"
	}
	managed := filepath.Join(nativeDir(d.root, agent, p), p.exe)
	candidates := []string{managed, filepath.Join(d.bin, name), name}
	if agent == "claudecode" {
		if home, err := os.UserHomeDir(); err == nil {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", name))
		}
		if appData := os.Getenv("APPDATA"); filepath.IsAbs(appData) {
			candidates = append(candidates, filepath.Join(appData, "npm", "node_modules", "@anthropic-ai", "claude-code", "node_modules", "@anthropic-ai", "claude-code-win32-x64", name))
		}
	}
	if agent == "dsh" {
		candidates = append(candidates, "node.exe")
	}
	for _, path := range candidates {
		f, err := exec.LookPath(path)
		if err != nil || !filepath.IsAbs(f) || !strings.EqualFold(filepath.Ext(f), ".exe") {
			continue
		}
		if agent == "dsh" && strings.EqualFold(filepath.Base(f), "node.exe") {
			if !regularScript(d.prefix(agent, f)[0]) {
				continue
			}
		}
		return f, nil
	}
	if agent == "dsh" {
		return "", errors.New("未找到 DSH。请用向导安装，或检查 dsh.exe、Node.js 和全局 @deepseek-ai/dsh")
	}
	return "", fmt.Errorf("未找到 %s。请在向导中安装 Windows x64 版", name)
}

const dshScript = "node_modules/@deepseek-ai/dsh/lib/bin.js"

// Prefix is deliberately an argv slice, never a shell command. This also
// handles non-ASCII user names and spaces in the Windows profile directory.
func (d *desktop) prefix(agent, binary string) []string {
	if agent != "dsh" || !strings.EqualFold(filepath.Base(binary), "node.exe") {
		return nil
	}
	managed := nativeDir(d.root, "dsh", nativePackages["dsh"])
	if strings.EqualFold(filepath.Dir(binary), managed) {
		return []string{filepath.Join(managed, dshScript)}
	}
	if appData := os.Getenv("APPDATA"); filepath.IsAbs(appData) {
		script := filepath.Join(appData, "npm", dshScript)
		if regularScript(script) {
			return []string{script}
		}
	}
	return []string{filepath.Join(filepath.Dir(binary), dshScript)}
}

func regularScript(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

func (d *desktop) install(agent string) error {
	p, ok := nativePackages[agent]
	if !ok {
		return errors.New("不支持的助手")
	}
	dir := nativeDir(d.root, agent, p)
	if agent == "dsh" {
		return installDSH(dir)
	}
	if info, err := os.Stat(filepath.Join(dir, p.exe)); err == nil && info.Mode().IsRegular() {
		return nil
	}
	client := http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get("https://registry.npmjs.org/" + p.archive)
	if err != nil {
		return errors.New("下载失败，请检查电脑能否连接 registry.npmjs.org")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载失败，npm 返回 HTTP %d", resp.StatusCode)
	}
	return installNative(dir, p, resp.Body)
}

func installNative(dir string, p nativePackage, r io.Reader) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	temp, err := os.MkdirTemp(parent, ".install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	f, err := os.Create(filepath.Join(temp, "native.tgz"))
	if err != nil {
		return err
	}
	defer f.Close()
	digest := sha512.New()
	const maxSize = 384 << 20
	n, err := io.Copy(io.MultiWriter(f, digest), io.LimitReader(r, maxSize+1))
	if err != nil {
		return errors.New("下载或写入失败，请检查网络和磁盘空间")
	}
	if n > maxSize || base64.StdEncoding.EncodeToString(digest.Sum(nil)) != p.digest {
		return errors.New("安装包 SHA-512 校验失败，已丢弃文件")
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer z.Close()
	root := filepath.Join(temp, "expanded")
	if err = unpackNative(root, z); err != nil {
		return err
	}
	if _, err = os.Stat(filepath.Join(root, p.exe)); err != nil {
		return errors.New("安装包未包含需要的助手程序")
	}
	return os.Rename(root, dir)
}

func unpackNative(root string, r io.Reader) error {
	tr := tar.NewReader(r)
	var total int64
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeDir {
			continue
		}
		name, ok := strings.CutPrefix(h.Name, "package/")
		if !ok || h.Typeflag != tar.TypeReg || !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, "\\:") {
			return errors.New("安装包内存在非法路径或链接")
		}
		total += h.Size
		if total > 1<<30 {
			return errors.New("解压文件过大")
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0700)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, tr)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
}
