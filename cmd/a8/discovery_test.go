package main

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func isolatedCLI(t *testing.T) *desktop {
	t.Helper()
	home := filepath.Join(t.TempDir(), "用户 目录")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", filepath.Join(home, "empty"))
	for _, key := range []string{"APPDATA", "LOCALAPPDATA", "ProgramFiles", "NPM_CONFIG_PREFIX", "CODEX_INSTALL_DIR", "CODEX_HOME"} {
		t.Setenv(key, filepath.Join(home, key))
	}
	return &desktop{root: filepath.Join(home, "data"), bin: filepath.Join(home, "app")}
}

func cliFixture(t *testing.T, path string, content []byte) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, content, 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestA8DiscoveryLocations(t *testing.T) {
	for _, tc := range []struct{ agent, base, rel string }{
		{"codex", "LOCALAPPDATA", "Programs/OpenAI/Codex/bin/codex.exe"},
		{"codex", "CODEX_INSTALL_DIR", "codex.exe"},
		{"codex", "CODEX_HOME", "packages/standalone/current/bin/codex.exe"},
		{"codex", "APPDATA", "npm/node_modules/@openai/codex/node_modules/@openai/codex-win32-x64/vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
		{"codex", "NPM_CONFIG_PREFIX", "node_modules/@openai/codex-win32-x64/vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
		{"claudecode", "APPDATA", "npm/node_modules/@anthropic-ai/claude-code-win32-x64/claude.exe"},
		{"claudecode", "APPDATA", "npm/node_modules/@anthropic-ai/claude-code/bin/claude.exe"},
		{"opencode", "APPDATA", "npm/node_modules/opencode-ai/node_modules/opencode-windows-x64/bin/opencode.exe"},
		{"opencode", "APPDATA", "npm/node_modules/opencode-windows-x64-baseline/bin/opencode.exe"},
		{"opencode", "HOME", ".opencode/bin/opencode.exe"},
	} {
		t.Run(tc.rel, func(t *testing.T) {
			d := isolatedCLI(t)
			want := cliFixture(t, filepath.Join(os.Getenv(tc.base), tc.rel), []byte("fixture"))
			if got, err := d.binary(tc.agent); err != nil || got != want {
				t.Fatalf("lookup %q != %q: %v", got, want, err)
			}
			p := nativePackages[tc.agent]
			managed := cliFixture(t, filepath.Join(nativeDir(d.root, tc.agent, p), p.exe), []byte("fixture"))
			if got, err := d.binary(tc.agent); err != nil || got != managed {
				t.Fatalf("lost managed priority: %q %v", got, err)
			}
		})
	}
}

func TestA8DiscoveryDSH(t *testing.T) {
	d := isolatedCLI(t)
	node := cliFixture(t, filepath.Join(os.Getenv("ProgramFiles"), "nodejs/node.exe"), []byte("fixture"))
	if _, err := d.binary("dsh"); err == nil {
		t.Fatal("node alone is not DSH")
	}
	entry := cliFixture(t, filepath.Join(os.Getenv("NPM_CONFIG_PREFIX"), dshScript), []byte("fixture"))
	if got, err := d.binary("dsh"); err != nil || got != node || d.prefix("dsh", got)[0] != entry {
		t.Fatalf("failed DSH lookup %q %v", got, err)
	}
}

func TestA8DiscoveryExclusions(t *testing.T) {
	d := isolatedCLI(t)
	path := filepath.Join(d.bin, "claude.exe")
	cliFixture(t, filepath.Join(d.bin, "claude.cmd"), []byte("@echo test"))
	cliFixture(t, path, []byte("echo \"Error: placeholder\""))
	if _, err := d.binary("claudecode"); err == nil || !strings.Contains(err.Error(), "安装 Claude Code") {
		t.Fatalf("accepted shim or missing actionable error: %v", err)
	}
	var pe [256]byte
	copy(pe[:], "MZ")
	binary.LittleEndian.PutUint32(pe[60:], 128)
	copy(pe[128:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(pe[128+92:], 2)
	cliFixture(t, path, pe[:])
	if _, err := d.binary("claudecode"); err == nil {
		t.Fatal("GUI mistaken for CLI")
	}
	binary.LittleEndian.PutUint16(pe[128+92:], 3)
	cliFixture(t, path, pe[:])
	if got, err := d.binary("claudecode"); err != nil || got != path {
		t.Fatalf("rejected console executable: %q %v", got, err)
	}
}

func TestA8DiscoveryDesktopBundles(t *testing.T) {
	isolatedCLI(t)
	for _, agent := range []string{"claudecode", "dsh", "codex", "other"} {
		if paths := bundledCLIs(agent); len(paths) != 0 {
			t.Fatalf("unexpected CLI paths for %s: %v", agent, paths)
		}
	}
	paths := bundledCLIs("opencode")
	if len(paths) != 3 {
		t.Fatalf("unexpected stable desktop candidates: %q", paths)
	}
	for _, path := range paths {
		if !filepath.IsAbs(path) || filepath.Base(path) != "opencode-cli.exe" {
			t.Fatalf("not a CLI candidate: %q", path)
		}
	}
	for _, invalid := range []string{"", ".", "relative", `\\host\share`} {
		t.Setenv("LOCALAPPDATA", invalid)
		if len(bundledCLIs("opencode")) != 0 {
			t.Fatalf("unexpected non-local path: %q", invalid)
		}
	}
}

func TestA8NativeFirstOrdering(t *testing.T) {
	for agent, name := range map[string]string{
		"codex": "codex.exe", "opencode": "opencode.exe", "claudecode": "claude.exe", "dsh": "dsh.exe",
	} {
		t.Run(agent, func(t *testing.T) {
			d := isolatedCLI(t)
			p := nativePackages[agent]
			dir := nativeDir(d.root, agent, p)
			managed := cliFixture(t, filepath.Join(dir, p.exe), []byte("fixture"))
			if agent == "dsh" {
				cliFixture(t, filepath.Join(dir, dshScript), []byte("managed"))
			}
			if got, err := d.nativeBinary(agent); err != nil || got != managed {
				t.Fatalf("missing fallback %q %v", got, err)
			}
			system := cliFixture(t, filepath.Join(os.Getenv("PATH"), name), []byte("fixture"))
			if got, err := d.nativeBinary(agent); err != nil || got != system {
				t.Fatalf("native-first picked %q %v", got, err)
			}
			if got, err := d.binary(agent); err != nil || got != managed {
				t.Fatalf("managed-first changed to %q %v", got, err)
			}
		})
	}
}

func TestA8NativeFirstNPMMarkers(t *testing.T) {
	for _, tc := range []struct{ agent, shim, exe string }{
		{"codex", "codex.cmd", "@openai/codex/node_modules/@openai/codex-win32-x64/vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
		{"opencode", "opencode.cmd", "opencode-ai/bin/opencode.exe"},
		{"claudecode", "claude.cmd", "@anthropic-ai/claude-code-win32-x64/claude.exe"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			d := isolatedCLI(t)
			dir := filepath.Join(t.TempDir(), "全局 npm")
			local := filepath.Join(dir, "node_modules", ".bin")
			t.Setenv("PATH", strings.Join([]string{".", "relative", local, dir}, string(os.PathListSeparator)))
			cliFixture(t, filepath.Join(dir, tc.shim), []byte("ignored"))
			cliFixture(t, filepath.Join(local, tc.shim), []byte("ignored"))
			cliFixture(t, filepath.Join(local, "node_modules", tc.exe), []byte("invalid"))
			if _, err := d.nativeBinary(tc.agent); err == nil {
				t.Fatal("accepted launcher or project-local CLI")
			}
			want := cliFixture(t, filepath.Join(dir, "node_modules", tc.exe), []byte("fixture"))
			if got, err := d.nativeBinary(tc.agent); err != nil || got != want {
				t.Fatalf("npm lookup %q %v", got, err)
			}
			if _, err := d.binary(tc.agent); err == nil {
				t.Fatal("legacy lookup changed")
			}
		})
	}
}

func TestA8NativeFirstDSH(t *testing.T) {
	d := isolatedCLI(t)
	npm, bin := filepath.Join(t.TempDir(), "自定义 npm"), t.TempDir()
	t.Setenv("PATH", npm+string(os.PathListSeparator)+bin)
	cliFixture(t, filepath.Join(npm, "dsh.cmd"), []byte("ignored"))
	node := cliFixture(t, filepath.Join(bin, "node.exe"), []byte("fixture"))
	if _, err := d.nativeBinary("dsh"); err == nil {
		t.Fatal("accepted node and marker without script")
	}
	cliFixture(t, filepath.Join(bin, "dsh.exe"), []byte("fixture"))
	pathScript := cliFixture(t, filepath.Join(npm, dshScript), []byte("path"))
	legacyScript := cliFixture(t, filepath.Join(os.Getenv("APPDATA"), "npm", dshScript), []byte("legacy"))
	managed := nativeDir(d.root, "dsh", nativePackages["dsh"])
	managedScript := cliFixture(t, filepath.Join(managed, dshScript), []byte("managed"))
	managedNode := cliFixture(t, filepath.Join(managed, "node.exe"), []byte("fixture"))
	if got, err := d.nativeBinary("dsh"); err != nil || got != node {
		t.Fatalf("DSH should prefer node + known script, got %q %v", got, err)
	}
	if d.nativePrefix("dsh", node)[0] != pathScript || d.prefix("dsh", node)[0] != legacyScript ||
		d.nativePrefix("dsh", managedNode)[0] != managedScript {
		t.Fatal("DSH script sources crossed")
	}
}
