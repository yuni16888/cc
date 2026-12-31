package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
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

// SHA256 from https://nodejs.org/dist/v24.22.3/SHASUMS256.txt.
// Use a private npm CLI only while installing. No npm install -g, PATH
// edits, elevation, lifecycle scripts, user npm credentials or system Node.
const (
	dshRuntime       = "node-v24.22.3-win-x64"
	dshRuntimeURL    = "https://nodejs.org/dist/v24.22.3/" + dshRuntime + ".zip"
	dshRuntimeDigest = "e612af99f626ab415ea225af6bce5c971feb448cb5cae250bb1c3fa50c5f7d9f"
	dshManifest      = `{"name":"a8-dsh","version":"0.4.0-rc.2","private":true,"dependencies":{"@deepseek-ai/dsh":"0.4.0-rc.2"}}`
)

var errBadNode = errors.New("Node.js 安装包校验失败，已取消安装")

func installDSH(dest string) error {
	if regularScript(filepath.Join(dest, "node.exe")) && regularScript(filepath.Join(dest, dshScript)) {
		return nil
	}
	if _, err := os.Lstat(dest); err == nil {
		return errors.New("DSH 安装目录不完整，请退出并移走 agents 下的 dsh-0.4.0-rc.2 后再试")
	}
	client := http.Client{Timeout: 10 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get(dshRuntimeURL)
	if err != nil {
		return errors.New("无法从 nodejs.org 下载 Node.js 24.22.3，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载 Node.js 失败，HTTP %d", resp.StatusCode)
	}
	return setupDSH(dest, resp.Body)
}
func setupDSH(dest string, r io.Reader) error {
	parent := filepath.Dir(dest)
	if err := os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".ds-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	runtime := filepath.Join(stage, "runtime")
	if err := extractNode(runtime, r); err != nil {
		return err
	}
	app := filepath.Join(stage, "app")
	if err = os.Mkdir(app, 0700); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(app, "package.json"), []byte(dshManifest), 0600); err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(app, "package-lock.json"), []byte(dshLock), 0600); err != nil {
		return err
	}
	// Force the bundled npm to use its integrity-pinned dependency graph.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, filepath.Join(runtime, "node.exe"), filepath.Join(runtime, "node_modules", "npm", "bin", "npm-cli.js"),
		"ci", "--ignore-scripts", "--no-audit", "--no-fund", "--no-update-notifier", "--registry=https://registry.npmjs.org/",
		"--cache="+filepath.Join(stage, "cache"), "--userconfig="+filepath.Join(stage, "user.npmrc"), "--globalconfig="+filepath.Join(stage, "global.npmrc"))
	cmd.Dir = app
	cmd.Env = []string{"PATH=" + runtime, "HOME=" + stage, "USERPROFILE=" + stage, "APPDATA=" + stage, "LOCALAPPDATA=" + stage, "TEMP=" + stage, "TMP=" + stage}
	for _, key := range []string{"SystemRoot", "SystemDrive", "WINDIR", "ComSpec", "PATHEXT", "HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY"} {
		if value := os.Getenv(key); value != "" {
			cmd.Env = append(cmd.Env, key+"="+value)
		}
	}
	hidden(cmd)
	if err = cmd.Run(); err != nil || !regularScript(filepath.Join(app, dshScript)) {
		return errors.New("DSH 固定依赖安装失败，请检查 npmjs.org 连接、系统版本和可用磁盘空间")
	}
	for _, file := range []string{"node.exe", "LICENSE"} {
		if err := os.Rename(filepath.Join(runtime, file), filepath.Join(app, file)); err != nil {
			return err
		}
	}
	return os.Rename(app, dest)
}

func extractNode(dir string, r io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(r, 64<<20))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != dshRuntimeDigest {
		return errBadNode
	}
	files, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return errBadNode
	}
	for _, entry := range files.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		rel, ok := strings.CutPrefix(entry.Name, dshRuntime+"/")
		if !ok || !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, "\\:") || !entry.Mode().IsRegular() {
			return errBadNode
		}
		if rel != "node.exe" && rel != "LICENSE" && !strings.HasPrefix(rel, "node_modules/npm/") {
			continue
		}
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		in, err := entry.Open()
		if err != nil {
			return errBadNode
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
		if err != nil {
			in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		in.Close()
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}
