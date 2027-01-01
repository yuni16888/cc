package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/chenhg5/cc-connect/internal/a8"
)

func sidecarFile(path string) string {
	info, err := os.Lstat(path)
	if err != nil || !filepath.IsAbs(path) || !info.Mode().IsRegular() || info.Size() < 1024 || desktopOrPlaceholder(path) {
		return ""
	}
	return path
}

func desktopBridge(agent string) string {
	switch agent {
	case "codex":
		return bundledCodex()
	case "opencode":
		for _, p := range bundledCLIs(agent) {
			if f := sidecarFile(p); f != "" {
				return f
			}
		}
	}
	return ""
}

func (d *desktop) resolve(p a8.Profile) (string, error) {
	if _, ok := a8.NativeAdapters[p.Agent]; ok {
		return localAgent(p.Agent)
	}
	if p.PreferLocal() {
		return d.nativeBinary(p.Agent)
	}
	if !p.UseDesktop {
		return d.binary(p.Agent)
	}
	if p.Agent == "dsh" {
		var r dshReport
		if p.DSHDesktopPath == "" {
			r = discoverDSH(nil) // migration of connections created before 0.7.3
		} else {
			r = inspectDSH([]dshCandidate{{p.DSHDesktopPath, "已保存的位置"}}, bundledDSHTrusted)
		}
		if r.usable() {
			return r.Path, nil
		}
		if r.Issue != "" {
			return "", errors.New(r.Issue)
		}
		return "", errors.New("未找到已绑定的 DeepSeek Harness，请在助手设置中重新选择安装目录")
	}
	if b := desktopBridge(p.Agent); b != "" {
		return b, nil
	}
	return "", errors.New("当前桌面版未提供可用的连接组件。请刷新或选择独立组件，不会自动安装。")
}

var versionPattern = regexp.MustCompile(`(?i)^(?:codex-cli\s+|v|dsh\s+|opencode\s+v?)?([0-9]+)\.[0-9]+\.[0-9]+(?:[.+-][0-9a-z.-]+)?(?: \(Claude Code\))?$`)

func usableVersion(agent string, raw string) bool {
	version := strings.TrimSpace(raw)
	m := versionPattern.FindStringSubmatch(version)
	if m == nil || agent == "codex" && !strings.HasPrefix(version, "codex-cli ") {
		return false
	}
	return agent != "opencode" || m[1] == "1" || m[1] == "2"
}

func (d *desktop) probeVersion(parent context.Context, p a8.Profile, path string) (string, error) {
	limit := 10 * time.Second
	if p.Agent == "dsh" {
		limit = time.Minute
	}
	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()
	args := d.launchPrefix(p, path)
	if p.Agent == "dsh" && p.UseDesktop {
		args = []string{"--expose-internals", filepath.Join(filepath.Dir(path), "resources", "app.asar", bundledDSHScript)}
	}
	cmd := exec.CommandContext(ctx, path, append(args, "--version")...)
	cmd.WaitDelay = time.Second
	if p.Agent == "dsh" && p.UseDesktop {
		cmd.Env = append(os.Environ(), "ELECTRON_RUN_AS_NODE=1")
	}
	hidden(cmd)
	b, e := cmd.Output()
	if e != nil {
		return "", errors.New("当前组件无法在 Windows 启动。请检查应用版本或选用独立组件，无需更改系统权限。")
	}
	if !usableVersion(p.Agent, string(b)) {
		return "", errors.New("无法确认组件版本兼容性，请选择受支持的独立组件。")
	}
	return strings.TrimSpace(string(b)), nil
}
