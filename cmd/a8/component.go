package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

// Optional community build of tdlib/telegram-bot-api. Installing requires
// explicit local consent. No runtime discovery of "latest" releases.
const componentURL = "https://github.com/SwissCore92/telegram-bot-api-bin/releases/download/v10.3/telegram-bot-api-v10.3-windows-amd64.zip"
const componentDigest = "fa04d68d1693f47e79c85ed62ce64b68e27ac0ca9b06e2a71540dca3746896cc"

var componentFiles = map[string]string{
	"LICENSE_1_0.txt":      "36266a8fd073568394cb81cdb2b124f7fdae2c64c1a7ed09db34b4d22efa2951",
	"libcrypto-3-x64.dll":  "e7218548652890d27516b2ebc926238fb9319838233b6fec39fd3211c2bc3735",
	"libssl-3-x64.dll":     "858c1b188fb5b8dedd221c00264bda83ba245212b0b805c67697c51f2d288488",
	"source-commit.txt":    "d0aaa5b77fadb7173736e444353df57725f2791172414bcf613b3e547ee135a5",
	"telegram-bot-api.exe": "8f63f6deb9a14601ca2e24d722c7b6dd12a3ff81123557bc01e719f0e72c381f",
	"z.dll":                "c441cae969702d4d662bedd05ad6b97df27699e545ebb7af13b590764408e64f",
}

var badComponent = errors.New("本地组件校验失败，请检查下载或删除 agents 下的 telegram-10.3 后重装")

func (d *desktop) componentDir() string { return filepath.Join(d.root, "agents", "telegram-10.3") }
func (d *desktop) hasComponent() bool {
	for name := range componentFiles {
		if s, err := os.Lstat(filepath.Join(d.componentDir(), name)); err != nil || !s.Mode().IsRegular() {
			return false
		}
	}
	return true
}
func verifyComponent(dir string) error {
	for name, digest := range componentFiles {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return badComponent
		}
		h := sha256.New()
		_, err = io.Copy(h, io.LimitReader(f, 100<<20))
		f.Close()
		if err != nil || fmt.Sprintf("%x", h.Sum(nil)) != digest {
			return badComponent
		}
	}
	return nil
}
func (d *desktop) installLocal() error {
	if d.hasComponent() && verifyComponent(d.componentDir()) == nil {
		return nil
	}
	client := http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 4 || r.URL.Scheme != "https" || r.URL.Hostname() != "release-assets.githubusercontent.com" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := client.Get(componentURL)
	if err != nil {
		return errors.New("无法访问 GitHub 下载组件，请检查网络")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return errors.New("下载未成功，请检查 GitHub 连接")
	}
	return d.unpackComponent(resp.Body)
}

func (d *desktop) unpackComponent(body io.Reader) error {
	data, err := io.ReadAll(io.LimitReader(body, 16<<20))
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != componentDigest {
		return badComponent
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(zr.File) != len(componentFiles) {
		return badComponent
	}
	dest := d.componentDir()
	parent := filepath.Dir(dest)
	if err = os.MkdirAll(parent, 0700); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(parent, ".tg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, z := range zr.File {
		if componentFiles[z.Name] == "" || z.UncompressedSize64 > 100<<20 {
			return badComponent
		}
		src, err := z.Open()
		if err != nil {
			return badComponent
		}
		dst, err := os.OpenFile(filepath.Join(stage, z.Name), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0700)
		if err != nil {
			src.Close()
			return badComponent
		}
		_, err = io.Copy(dst, src)
		src.Close()
		closeErr := dst.Close()
		if err != nil || closeErr != nil {
			return badComponent
		}
	}
	if err = verifyComponent(stage); err != nil {
		return err
	}
	// Serialize activation with process starts. Preserve the previous directory
	// for recovery instead of deleting any unrecognized user files.
	d.Lock()
	defer d.Unlock()
	if d.local != nil || d.data.Local.Enabled {
		return errors.New("请关闭大文件模式后再修复组件")
	}
	if _, e := os.Lstat(dest); os.IsNotExist(e) {
		return os.Rename(stage, dest)
	}
	old := dest + ".previous-" + nonce(5)
	if os.Rename(dest, old) != nil {
		return errors.New("组件目录被占用，请退出其他实例后重试")
	}
	if err = os.Rename(stage, dest); err != nil {
		if os.Rename(old, dest) != nil {
			return errors.New("请检查 agents 目录下的 telegram-10.3.previous 备份")
		}
		return err
	}
	d.record("本地组件已修复，旧目录保留在 agents 下")
	return nil
}
