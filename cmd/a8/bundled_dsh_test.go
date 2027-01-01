package main

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledDSH(t *testing.T) {
	const launcher = `@echo off
setlocal DisableDelayedExpansion
set "ELECTRON_RUN_AS_NODE=1"
"%~dp0..\..\..\..\DeepSeek Harness.exe" --expose-internals "%~dp0..\..\..\app.asar\dsh\node_modules\@deepseek-ai\dsh-desktop-host\lib\cli.js" %*
exit /b %errorlevel%
`
	root := filepath.Join(t.TempDir(), "自选位置", "工具 3")
	write := func(relative string, data []byte) string {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	exe := write("DeepSeek Harness.exe", []byte("not executable"))
	wrapper := "resources/runtime/cli/bin/dsh.cmd"
	write(wrapper, []byte(strings.ReplaceAll(launcher, "\n", "\r\n")))
	archive := "resources/app.asar"
	fixture := func(script string) []byte {
		var record any = map[string]any{"offset": "0", "size": 1}
		parts := strings.Split(script, "/")
		for i := len(parts) - 1; i >= 0; i-- {
			record = map[string]any{"files": map[string]any{parts[i]: record}}
		}
		data, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		n := uint32(len(data))
		size := 8 + (n+3)/4*4
		var b bytes.Buffer
		if err := binary.Write(&b, binary.LittleEndian, [4]uint32{4, size, size - 4, n}); err != nil {
			t.Fatal(err)
		}
		b.Write(data)
		b.Write(make([]byte, size-8-n+1))
		return b.Bytes()
	}
	trusted := func(path string) bool { return path == exe }
	reject := func(root string, check func(string) bool) {
		t.Helper()
		if a, b, _ := checkDSHBundle(root, check); a != "" || b != "" {
			t.Fatalf("unexpected bundle %q %q", a, b)
		}
	}
	reject(root, trusted)
	reject(".", trusted)
	write(archive, fixture("unrelated.js"))
	reject(root, trusted)
	valid := fixture(bundledDSHScript)
	write(archive, valid[:len(valid)-1])
	reject(root, trusted)
	asar := write(archive, valid)
	reject(root, func(string) bool { return false })
	if a, b, _ := checkDSHBundle(root, trusted); a != exe || b != filepath.Join(asar, bundledDSHScript) {
		t.Fatalf("missing bundle %q %q", a, b)
	}
	paths := []dshCandidate{{exe, "Windows 安装记录"}, {exe, "快捷方式"}}
	if result := inspectDSH(paths, trusted); !result.usable() || result.Path != exe || result.Source != "Windows 安装记录" {
		t.Fatalf("valid desktop not selected: %+v", result)
	}
	if result := inspectDSH(paths, func(string) bool { return false }); result.usable() || !strings.Contains(result.Issue, "签名") {
		t.Fatalf("unexpected trust status: %+v", result)
	}
	write(wrapper, []byte(launcher+"rem modified"))
	reject(root, trusted)
}
