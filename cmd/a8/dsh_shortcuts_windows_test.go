package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHShortcutDiscovery(t *testing.T) {
	root := t.TempDir()
	write := func(name string, data []byte) string {
		p := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(p), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	exe := write("安装目录/DeepSeek Harness.exe", []byte("fixture"))
	other := write("alternate/DeepSeek Harness.exe", []byte("fixture"))
	write("Programs/DeepSeek Harness/DeepSeek Harness.lnk", dshTestLink(exe, true))
	write("Desktop/DeepSeek Harness.lnk", dshTestLink(strings.ToUpper(exe), true))
	write("Desktop/DeepSeek broken.lnk", []byte("invalid"))
	write("Desktop/unrelated.lnk", dshTestLink(other, true))
	write("Desktop/DeepSeek Internet.lnk", dshTestLink(`\\remote\share\DeepSeek Harness.exe`, true))
	write("Programs/DeepSeek Tools/DeepSeek Other/DeepSeek.lnk", dshTestLink(other, true))
	got := dshScanLinks([]string{filepath.Join(root, "Programs"), filepath.Join(root, "Desktop")})
	if len(got) != 1 || !strings.EqualFold(got[0], exe) {
		t.Fatalf("wrong shortcut targets: %v", got)
	}
	for _, p := range []string{`\\host\share\DeepSeek Harness.exe`, `\\?\C:\DeepSeek Harness.exe`, `..\DeepSeek Harness.exe`, other + ":zone", root + `\..\DeepSeek Harness.exe`} {
		if dshShortcutLocal(p, false) {
			t.Fatalf("unexpected local path %q", p)
		}
	}
}
