package a8

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// configureClaude uses Claude's stdio permission handler. Keep agent credentials
// out of argv, the native settings file, and the global provider switcher.
func configureClaude(x Envelope, p Profile, opts map[string]any) error {
	p = p.ResolveAuth()
	opts["mode"] = "default"
	args := []string{x.Binary, "--permission-mode", "default", "--settings", `{"disableAllHooks":true,"permissions":{"ask":["Write","Edit","NotebookEdit","Bash","PowerShell","WebFetch","WebSearch","mcp__*"]}}`}
	if p.Auth == "existing" {
		opts["cmd"] = append(args, "--setting-sources", "user")
		if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
			opts["env"] = map[string]string{"CLAUDE_CONFIG_DIR": dir}
		}
		return nil
	}
	if !filepath.IsAbs(x.StateDir) {
		return errors.New("Claude Code 独立数据目录无效")
	}
	// Claude appends /v1/messages itself. Preserve a relay's route prefix.
	base := strings.TrimSuffix(strings.TrimRight(p.Base, "/"), "/v1")
	id := sha256.Sum256([]byte(p.ID + "\x00" + p.Auth + "\x00" + base))
	dir := filepath.Join(x.StateDir, fmt.Sprintf("claude-%x", id[:12]))
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("创建 Claude Code 独立目录失败: %w", err)
	}
	opts["cmd"] = append(args, "--setting-sources=")
	opts["a8_api"] = true
	opts["env"] = map[string]string{"CLAUDE_CONFIG_DIR": dir, "ANTHROPIC_BASE_URL": base, "ANTHROPIC_API_KEY": p.Key, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1", "DISABLE_AUTOUPDATER": "1"}
	var models [][2]string
	for _, m := range p.Options() {
		models = append(models, [2]string{m.Model, m.Alias})
	}
	opts["a8_models"] = models
	return nil
}
