package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopApps(t *testing.T) {
	local := t.TempDir()
	programs := filepath.Join(local, "Programs")
	missing := func(string) string { return "missing" }
	for name, state := range inspectDesktopApps(local, programs, missing) {
		if name != "dsh" && state != "missing" {
			t.Fatalf("%s got %q", name, state)
		}
	}
	check := func(family string) string {
		if family == "Claude_pzs8sxrjxfjjc" {
			return "installed"
		}
		return "missing"
	}
	if inspectDesktopApps(local, programs, check)["claudecode"] != "installed" {
		t.Fatal("missing Claude MSIX")
	}
	for _, name := range []string{"AnthropicClaude/Claude.exe", "Programs/ai.opencode.desktop/opencode-desktop.exe", "Programs/DeepSeek Harness/DeepSeek Harness.exe"} {
		path := filepath.Join(local, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	state := inspectDesktopApps(local, programs, missing)
	if state["claudecode"] != "installed" || state["dsh"] != "unknown" || state["opencode"] != "installed" || state["codex"] != "missing" {
		t.Fatalf("unexpected desktop detection: %v", state)
	}
	if desktopFiles("", "OpenCode.exe") != "unknown" || desktopFiles(local, "Programs") != "missing" {
		t.Fatal("unavailable path or directory treated as installation")
	}
}

func TestDesktopAppsPlatform(t *testing.T) {
	status := detectDesktopApps()
	for _, key := range []string{"codex", "claudecode", "opencode", "dsh"} {
		switch status[key] {
		case "installed", "missing", "unknown", "unsupported":
		default:
			t.Errorf("unexpected desktop status for %s", key)
		}
	}
	t.Log(status)
}
