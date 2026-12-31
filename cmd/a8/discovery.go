package main

import (
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var cliNames = map[string]string{
	"codex": "Codex CLI", "claudecode": "Claude Code",
	"dsh": "DeepSeek Harness", "opencode": "OpenCode CLI",
}

// Only absolute per-user or installer roots, never a project node_modules
// directory. No shell, shim, npm invocation or scan of the user's profile.
func npmPrefixes() []string {
	var prefixes []string
	if appData := os.Getenv("APPDATA"); filepath.IsAbs(appData) {
		prefixes = append(prefixes, filepath.Join(appData, "npm"))
	}
	if custom := os.Getenv("NPM_CONFIG_PREFIX"); filepath.IsAbs(custom) {
		prefixes = append(prefixes, custom)
	}
	return prefixes
}

func extraCLIPaths(agent, name string) []string {
	var paths []string
	add := func(base, rel string) {
		if filepath.IsAbs(base) {
			paths = append(paths, filepath.Join(base, rel))
		}
	}
	home, _ := os.UserHomeDir()
	local := os.Getenv("LOCALAPPDATA")
	switch agent {
	case "codex":
		// Standalone installer: https://chatgpt.com/codex/install.ps1
		add(os.Getenv("CODEX_INSTALL_DIR"), name)
		add(local, "Programs/OpenAI/Codex/bin/codex.exe")
		root := os.Getenv("CODEX_HOME")
		if root == "" && filepath.IsAbs(home) {
			root = filepath.Join(home, ".codex")
		}
		add(root, "packages/standalone/current/bin/codex.exe")
		add(root, "packages/standalone/current/codex.exe")
	case "dsh":
		// A Node executable is only accepted with the companion DSH entry.
		add(os.Getenv("ProgramFiles"), "nodejs/node.exe")
		add(local, "Programs/nodejs/node.exe")
		return paths
	case "opencode":
		add(home, ".opencode/bin/opencode.exe")
	}
	add(home, ".local/bin/"+name)
	for _, prefix := range npmPrefixes() {
		root := filepath.Join(prefix, "node_modules")
		// Depending on npm's install strategy native optional dependencies
		// sit below the wrapper or are hoisted next to it.
		platform := func(wrapper, pkg, exe string) {
			add(root, wrapper+"/node_modules/"+pkg+"/"+exe)
			add(root, pkg+"/"+exe)
		}
		switch agent {
		case "codex":
			platform("@openai/codex", "@openai/codex-win32-x64", nativePackages[agent].exe)
			add(root, "@openai/codex/"+nativePackages[agent].exe)
		case "claudecode":
			platform("@anthropic-ai/claude-code", "@anthropic-ai/claude-code-win32-x64", name)
			add(root, "@anthropic-ai/claude-code/bin/claude.exe")
		case "opencode":
			// The canonical installed copy is selected for the CPU by npm.
			add(root, "opencode-ai/bin/opencode.exe")
			for _, pkg := range []string{"opencode-windows-x64-baseline", "opencode-windows-x64"} {
				platform("opencode-ai", pkg, "bin/opencode.exe")
			}
		}
	}
	return paths
}

// The desktop apps may also be called Claude.exe, Codex.exe or OpenCode.exe.
// Inspect only the DOS header, PE signature and subsystem, never the whole file.
// This is a negative filter, not a claim about authenticity or CLI health.
func desktopOrPlaceholder(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return true
	}
	defer f.Close()
	var header [64]byte
	n, _ := io.ReadFull(f, header[:])
	if !strings.HasPrefix(string(header[:n]), "MZ") {
		// Claude Code and OpenCode ship a text stub until npm postinstall
		// succeeds. The .exe extension alone doesn't make it runnable.
		return strings.HasPrefix(strings.ToLower(string(header[:n])), "echo ")
	}
	if n < len(header) {
		return false
	}
	offset := int64(binary.LittleEndian.Uint32(header[60:]))
	// IMAGE_OPTIONAL_HEADER.Subsystem is at offset 68 in PE32 and PE32+.
	var pe [4 + 20 + 68 + 2]byte
	if _, err := f.ReadAt(pe[:], offset); err != nil || string(pe[:4]) != "PE\x00\x00" {
		return false
	}
	return binary.LittleEndian.Uint16(pe[92:]) == 2 // IMAGE_SUBSYSTEM_WINDOWS_GUI
}

// bundledCLIs returns candidate paths only. The CLI bundled with desktop can be
// a different major release; callers must verify compatibility separately.
// See anomalyco/opencode v2.7.0 packages/desktop/apps/desktop/src/workspace/
// servers/sidecar/cli.rs (find_bundled_cli, find_official_app_cli) and
// crates/win-install/src/product.rs. Never substitute the desktop executable.
func bundledCLIs(agent string) []string {
	local := os.Getenv("LOCALAPPDATA")
	if agent != "opencode" || !filepath.IsAbs(local) || len(filepath.VolumeName(local)) > 2 {
		return nil
	}
	return []string{
		filepath.Join(local, "Programs", "ai.opencode.desktop", "opencode-cli.exe"),
		filepath.Join(local, "Programs", "ai.opencode.desktop", "resources", "opencode-cli.exe"),
		filepath.Join(local, "Programs", "OpenCode", "resources", "opencode-cli.exe"),
	}
}
