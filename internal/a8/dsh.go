package a8

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Use the upstream ACP profile. Isolate managed sessions from native stored
// credentials, which DSH deliberately resolves before environment variables.
func configureDSH(x Envelope, p Profile, opts map[string]any) error {
	opts["cmd"] = append([]string{x.Binary}, x.Prefix...)
	opts["display_name"] = "DeepSeek Harness"
	opts["a8_dsh"] = true
	if p.KeepDSHOpen {
		opts["a8_keep_dsh"] = true
	}
	delete(opts, "provider")
	env := map[string]string{"DSH_PERMISSION_MODE": "read-only", "DSH_TELEMETRY_DISABLED": "1"}
	opts["env"] = env
	if p.UseDesktop {
		entry := filepath.Join(filepath.Dir(x.Binary), "resources", "app.asar", "dsh", "node_modules", "@deepseek-ai", "dsh-desktop-host", "lib", "cli.js")
		if filepath.Base(x.Binary) != "DeepSeek Harness.exe" || len(x.Prefix) != 1 || x.Prefix[0] != entry {
			return errors.New("桌面组件入口不匹配")
		}
		opts["cmd"] = []string{x.Binary, "--expose-internals", entry}
		env["ELECTRON_RUN_AS_NODE"] = "1"
	}
	if !filepath.IsAbs(x.StateDir) || p.Auth != "existing" && (p.Protocol != "chat" || p.Model == "") {
		return errors.New("DeepSeek Harness 需要本机配置目录，托管模式还需聊天接口和模型")
	}
	// Reuse history across key rotations, never across provider endpoints.
	id := sha256.Sum256([]byte(p.ID + "\x00" + p.Auth + "\x00" + strings.TrimRight(p.Base, "/")))
	home := filepath.Join(x.StateDir, fmt.Sprintf("dsh-%x", id[:12]))
	if err := os.MkdirAll(home, 0700); err != nil {
		return err
	}
	patch := []map[string]any{
		{"id": "session-log-deepseek", "config": map[string]bool{"enabled": false}},
		{"id": "sandbox-policy", "config": map[string]string{"mode": "read-only", "workspaceRoot": p.Dir}},
		{"id": "approval", "config": map[string]string{"policy": "ask"}},
	}
	if p.Auth != "existing" {
		env["DSH_HOME"] = home
		provider := "deepseek-official"
		if p.Auth == "official" {
			env["DEEPSEEK_API_KEY"] = p.Key
			env["DEEPSEEK_BASE_URL"] = "https://api.deepseek.com"
		} else {
			provider = "a8"
			env["A8_RELAY_KEY"] = p.Key
			env["DEEPSEEK_API_KEY"] = ""
			env["DEEPSEEK_BASE_URL"] = strings.TrimRight(p.Base, "/")
			var models []map[string]string
			for _, m := range p.Options() {
				models = append(models, map[string]string{"id": m.Model})
			}
			cfg := map[string]any{"apiKeyEnv": "A8_RELAY_KEY", "api": "openai-completions", "baseURL": strings.TrimRight(p.Base, "/"), "models": models}
			patch = append(patch, map[string]any{"id": "llm-pi-ai", "config": map[string]any{"providers": map[string]any{provider: cfg}}})
		}
		opts["dsh_provider"] = provider
		patch = append(patch, map[string]any{"id": "acp", "config": map[string]string{"provider": provider, "model": p.Model}})
	}
	data, err := json.Marshal(patch)
	if err != nil {
		return err
	}
	// This override is private to A8, including for native credentials.
	path := filepath.Join(home, "a8-acp.patch.yml")
	opts["args"] = []string{"--profile", "acp", "--patch", path}
	return os.WriteFile(path, data, 0600)
}
