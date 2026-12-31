package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeStatusFiles(t *testing.T) {
	for _, tc := range []struct{ agent, file, override, target string }{
		{"codex", ".codex/auth.json", "CODEX_HOME", "config.toml"},
		{"claudecode", ".claude/settings.json", "CLAUDE_CONFIG_DIR", ".credentials.json"},
		{"dsh", ".dsh/.credentials.yaml", "DSH_HOME", "profiles/acp/cordis.patch.yml"},
		{"opencode", ".local/share/opencode/auth.json", "XDG_DATA_HOME", "opencode/auth.json"},
		{"opencode", ".config/opencode/opencode.jsonc", "XDG_CONFIG_HOME", "opencode/opencode.json"},
	} {
		t.Run(tc.override, func(t *testing.T) {
			home := t.TempDir()
			ctx := context.Background()
			env := map[string]string{}
			read := func(name string) string { return env[name] }
			write := func(path string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte("private_marker"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			check := func(want bool) {
				t.Helper()
				for agent, msg := range nativeHints(ctx, home, read) {
					if (msg != "") != (want && agent == tc.agent) || strings.Contains(msg, home) || strings.Contains(msg, "private_marker") || strings.Contains(msg, "已登录") || (msg != "" && !strings.Contains(msg, "未验证")) {
						t.Fatalf("unexpected hint for %s: %q", agent, msg)
					}
				}
			}
			check(false)
			write(filepath.Join(home, tc.file))
			check(true)
			env[tc.override] = "relative"
			check(false)
			env[tc.override] = filepath.Join(home, "另一用户 private_marker")
			check(false)
			write(filepath.Join(env[tc.override], tc.target))
			check(true)
		})
	}
}

func TestNativeStatusEnv(t *testing.T) {
	home := t.TempDir()
	for _, key := range []string{"CODEX_HOME", "CLAUDE_CONFIG_DIR", "DSH_HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "OPENCODE_CONFIG_DIR"} {
		t.Setenv(key, home)
	}
	t.Setenv("OPENCODE_CONFIG", "")
	for _, key := range []string{"OPENAI_API_KEY", "ANTHROPIC_AUTH_TOKEN", "DEEPSEEK_API_KEY", "OPENCODE_CONFIG_CONTENT"} {
		t.Setenv(key, "private_marker")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	d := new(desktop)
	for agent, hint := range d.nativeStatus(ctx) {
		if !strings.Contains(hint, "未验证") || strings.Contains(hint, "private_marker") {
			t.Errorf("invalid %s hint", agent)
		}
	}
	cancel()
	for agent, hint := range d.nativeStatus(ctx) {
		if hint != "" {
			t.Errorf("cancelled request returned %s", agent)
		}
	}
}

func TestNativeStatusMetadataOnly(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	env := map[string]string{"OPENCODE_CONFIG_DIR": root}
	read := func(name string) string { return env[name] }
	hint := func() string { return nativeHints(ctx, "", read)["opencode"] }
	if err := os.Mkdir(filepath.Join(root, "opencode.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if hint() != "" {
		t.Fatal("directory counted as config")
	}
	cfg := filepath.Join(root, "custom.jsonc")
	if err := os.WriteFile(cfg, []byte("unreadable"), 0000); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.Chmod(cfg, 0600); err != nil {
			t.Error(err)
		}
	}()
	env["OPENCODE_CONFIG"] = cfg
	if hint() == "" {
		t.Fatal("custom config path not detected")
	}
	if err := os.Symlink(cfg, filepath.Join(root, "opencode.jsonc")); err == nil {
		delete(env, "OPENCODE_CONFIG")
		if hint() != "" {
			t.Fatal("followed a symlink")
		}
	}
}
