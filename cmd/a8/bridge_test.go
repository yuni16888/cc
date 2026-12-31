package main

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/chenhg5/cc-connect/internal/a8"
)

func TestA8BridgeVersion(t *testing.T) {
	for _, tc := range []struct {
		k, v string
		want bool
	}{
		{"codex", "codex-cli 0.180.0", true}, {"codex", "codex-cli 0.142.0-alpha.6", true}, {"codex", "0.180.0", false}, {"codex", "Desktop", false}, {"codex", "codex-cli 0.180.0\nsecret", false},
		{"claudecode", "2.1.358 (Claude Code)", true}, {"dsh", "0.4.0-rc.2", true}, {"opencode", "1.19.6", true}, {"opencode", "2.7.0", true}, {"opencode", "opencode v2.7.0", true}, {"opencode", "3.0.0", false},
	} {
		if usableVersion(tc.k, tc.v) != tc.want {
			t.Errorf("unexpected %q", tc.v)
		}
	}
}
func TestA8BridgeIsolation(t *testing.T) {
	d := isolatedCLI(t)
	p := a8.Profile{Agent: "claudecode", UseDesktop: true, Auth: "existing"}
	path := cliFixture(t, filepath.Join(d.bin, "claude.exe"), []byte("#!/bin/sh\necho '2.1.358 (Claude Code)'\n"))
	if _, e := d.resolve(p); e == nil {
		t.Fatal("unexpected fallback to standalone executable")
	}
	p.UseDesktop = false
	if got, e := d.resolve(p); e != nil || got != path {
		t.Fatal(got, e)
	}
	if runtime.GOOS != "windows" {
		if _, e := d.probeVersion(context.Background(), p, path); e != nil {
			t.Fatal(e)
		}
	}
	for _, key := range []string{"codex", "claudecode", "dsh", "opencode"} {
		if _, ok := detectDesktopApps()[key]; !ok {
			t.Fatal(key)
		}
	}
}
func TestA8OtherCommandsPassive(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	name := "gemini"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	cliFixture(t, filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"))
	m := otherCommands()
	if !m["gemini"] || m["kimi"] || len(m) != 10 {
		t.Fatal(m)
	}
	if entries, e := os.ReadDir(dir); e != nil || len(entries) != 1 {
		t.Fatal(entries, e)
	}
}

func TestA8LoginMissingPreservesProfile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture")
	}
	d, p := qaDesktop(t)
	t.Setenv("PATH", d.bin)
	cliFixture(t, filepath.Join(d.bin, "codex.exe"), []byte("#!/bin/sh\necho 'Not logged in' >&2\nexit 1\n"))
	p.Auth = "existing"
	q := request{Action: "save", User: d.data.User, P: p}
	if _, err := d.action(q, &pairing{}); err == nil || !strings.Contains(err.Error(), "官方登录") {
		t.Fatalf("unexpected %v", err)
	}
	if d.data.Profiles[0].Auth == "existing" {
		t.Fatal("overwrote previous credentials")
	}
}
