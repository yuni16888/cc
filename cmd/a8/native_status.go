package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

// nativeStatus reports configuration hints only. The wizard checks component
// availability separately; do not start an assistant or check authentication.
func (d *desktop) nativeStatus(ctx context.Context) map[string]string {
	home, _ := os.UserHomeDir()
	return nativeHints(ctx, home, os.Getenv)
}

func nativeHints(ctx context.Context, home string, env func(string) string) map[string]string {
	hints := map[string]string{"codex": "", "claudecode": "", "dsh": "", "opencode": ""}
	if ctx.Err() != nil {
		return hints
	}
	dir := func(key, fallback string) string {
		if override := env(key); override != "" {
			return override // Never fall back to a different account on invalid overrides.
		}
		if home == "" {
			return ""
		}
		return filepath.Join(home, fallback)
	}
	has := func(root string, files ...string) bool {
		for _, file := range files {
			if filepath.IsAbs(root) && nativeFile(ctx, filepath.Join(root, file)) {
				return true
			}
		}
		return false
	}
	set := func(names ...string) bool {
		for _, name := range names {
			if env(name) != "" {
				return true
			}
		}
		return false
	}
	const (
		credentials = "发现凭据文件，未验证"
		settings    = "发现用户配置文件，未验证"
		variable    = "发现 API 环境变量，未验证"
	)
	codex := dir("CODEX_HOME", ".codex")
	switch {
	case has(codex, "auth.json"):
		hints["codex"] = credentials
	case set("OPENAI_API_KEY", "CODEX_API_KEY"):
		hints["codex"] = variable
	case has(codex, "config.toml"):
		hints["codex"] = settings
	}
	claude := dir("CLAUDE_CONFIG_DIR", ".claude")
	switch {
	case has(claude, ".credentials.json"):
		hints["claudecode"] = credentials
	case set("ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"):
		hints["claudecode"] = "发现认证环境变量，未验证"
	case has(claude, "settings.json"):
		hints["claudecode"] = settings
	}
	dsh := dir("DSH_HOME", ".dsh")
	switch {
	case has(dsh, ".credentials.yaml"):
		hints["dsh"] = credentials
	case set("DEEPSEEK_API_KEY"):
		hints["dsh"] = variable
	case has(dsh, "profiles/acp/cordis.patch.yml"):
		hints["dsh"] = "发现 ACP 配置文件，未验证"
	case has(dsh, "profiles/desktop/cordis.patch.yml"):
		hints["dsh"] = "发现桌面配置，未验证 ACP"
	}
	// OpenCode v2 can import v1 auth.json into its database. Do not inspect
	// database contents or infer credentials from database existence.
	switch {
	case has(dir("XDG_DATA_HOME", ".local/share"), "opencode/auth.json"):
		hints["opencode"] = "发现旧版凭据文件，未验证"
	case set("OPENCODE_API_KEY", "OPENCODE_CONFIG_CONTENT"):
		hints["opencode"] = "发现助手环境变量，未验证"
	case nativeFile(ctx, env("OPENCODE_CONFIG")),
		has(env("OPENCODE_CONFIG_DIR"), "opencode.json", "opencode.jsonc"),
		has(dir("XDG_CONFIG_HOME", ".config"), "opencode/opencode.json", "opencode/opencode.jsonc"):
		hints["opencode"] = settings
	}
	return hints
}

// Inspect metadata only. Walk down from the local root without following
// symlinks, junctions or remote paths. A missing file proves nothing.
func nativeFile(ctx context.Context, name string) bool {
	if ctx.Err() != nil || !filepath.IsAbs(name) || !nativeLocal(name) {
		return false
	}
	clean := filepath.Clean(name)
	root := filepath.VolumeName(clean) + string(filepath.Separator)
	parts := strings.Split(strings.TrimPrefix(clean, root), string(filepath.Separator))
	for i, part := range parts {
		if ctx.Err() != nil || part == "" || strings.Contains(part, ":") {
			return false
		}
		root = filepath.Join(root, part)
		info, err := os.Lstat(root)
		if err != nil || info.Mode()&os.ModeSymlink != 0 {
			return false
		}
		if i == len(parts)-1 {
			return info.Mode().IsRegular() && info.Size() > 0
		}
		if !info.IsDir() {
			return false
		}
	}
	return false
}
