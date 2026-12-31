package main

import (
	"os"
	"path/filepath"
)

// The checks only inform desktop setup. Never use a desktop path to launch a
// CLI, read credentials, or infer a successful sign-in.
func inspectDesktopApps(local, programs string, family func(string) string) map[string]string {
	// Anthropic.Claude MSIX family and legacy per-user Squirrel location.
	claude := family("Claude_pzs8sxrjxfjjc")
	if claude != "installed" {
		previous := desktopFiles(local, "AnthropicClaude/Claude.exe")
		if claude == "missing" || previous == "installed" {
			claude = previous
		}
	}

	return map[string]string{
		"codex":      detectChatGPTFamilies(family),
		"claudecode": claude,
		// OpenCode's win-install/src/product.rs specifies the stable
		// folder, the native executable and its Electron predecessor.
		"opencode": desktopFiles(programs, "ai.opencode.desktop/opencode-desktop.exe", "ai.opencode.desktop/OpenCode.exe"),
		// deepseek-harness/apps/desktop/scripts/electron-builder-config.mjs
		// specifies a per-user NSIS install with this product name.
		"dsh": desktopFiles(programs, "DeepSeek Harness/DeepSeek Harness.exe"),
	}
}

func desktopFiles(root string, names ...string) string {
	if !filepath.IsAbs(root) || len(filepath.VolumeName(root)) > 2 {
		// Skip unavailable or redirected UNC paths.
		return "unknown"
	}
	status := "missing"
	for _, name := range names {
		info, err := os.Lstat(filepath.Join(root, name))
		switch {
		case err == nil && info.Mode().IsRegular() && info.Size() > 0:
			return "installed"
		case err != nil && !os.IsNotExist(err):
			status = "unknown"
		}
	}
	return status
}
