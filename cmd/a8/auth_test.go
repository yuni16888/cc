package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestA8AuthDetection(t *testing.T) {
	for _, test := range []struct {
		agent, raw, expect string
		status             int
		login              bool
	}{
		{"claudecode", `{"loggedIn":true,"email":"sensitive"}`, "已检测", 0, false},
		{"claudecode", `{"loggedIn":false,"authMethod":"none"}`, "未登录", 1, true},
		{"claudecode", `{"loggedIn":false}`, "未返回", 1, false},
		{"claudecode", `{"loggedIn":true}`, "未返回", 1, false},
		{"claudecode", `unreadable sensitive`, "未返回", 0, false},
		{"codex", "Not logged in\r\n", "未检测到 Codex 官方登录", 1, true},
		{"codex", "Not logged in", "无法确认", 0, false},
		{"codex", "Logged in using an API key - sensitive", "API Key", 0, false},
		{"codex", "Logged in using ChatGPT", "ChatGPT", 0, false},
		{"codex", "logged in with sensitive", "已有登录信息", 0, false},
		{"opencode", "\x1b[0m\n┌  Credentials \x1b[90msensitive\n│\n└  0 credentials\n", "未列出", 0, true},
		{"opencode", "└  1 credential\r\n", "已列出", 0, false},
		{"opencode", "└  12 credentials\n", "已列出", 0, false},
		{"opencode", "└  0 credentials\n└  1 environment variable\n", "环境变量", 0, false},
		{"opencode", "└  0 credentials\n", "无法确认", 1, false},
		{"opencode", "error sensitive", "无法确认", 0, false},
	} {
		got := authSummary(test.agent, test.status, test.raw)
		if got.canLogin != test.login || !strings.Contains(got.message, test.expect) || strings.Contains(got.message, "sensitive") {
			t.Fatalf("state mismatch %s: %v", test.agent, got)
		}
	}
}

func TestA8AuthActionDoesNotOverwrite(t *testing.T) {
	d := &desktop{root: t.TempDir(), bin: t.TempDir()}
	if _, err := d.authAction("logout", "codex"); err == nil {
		t.Fatal("unexpected logout")
	}
	if _, err := d.authAction("login", "../../bad"); err == nil {
		t.Fatal("unexpected program")
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.WriteFile(filepath.Join(d.bin, "codex.exe"), []byte("#!/bin/sh\n[ \"$*\" = \"login status\" ] || exit 9\necho 'Logged in using an API key - sensitive' >&2\n"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"authStatus", "login"} {
		out, err := d.authAction(action, "codex")
		if err != nil || strings.Contains(fmt.Sprint(out), "sensitive") || !strings.Contains(fmt.Sprint(out), "API Key") {
			t.Fatalf("%v %v", out, err)
		}
	}
}
