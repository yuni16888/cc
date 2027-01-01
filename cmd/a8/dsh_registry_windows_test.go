package main

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// Opt in only in an isolated Wine prefix. Never write to a real Windows
// user's uninstall inventory, even if the test environment flag is set.
func TestA8DSHRegistryWindows(t *testing.T) {
	if os.Getenv("A8_TEST_DSH_REGISTRY") != "1" ||
		windows.NewLazySystemDLL("ntdll.dll").NewProc("wine_get_version").Find() != nil {
		t.Skip("requires a disposable Wine prefix and A8_TEST_DSH_REGISTRY=1")
	}
	const base = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\`
	name := base + "A8-DSH-Fixture-" + rand.Text()
	key, exists, err := registry.CreateKey(registry.CURRENT_USER, name, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	if exists {
		_ = key.Close()
		t.Fatal("refuse to modify a pre-existing registry entry")
	}
	t.Cleanup(func() {
		if err := key.Close(); err != nil {
			t.Error(err)
		}
		if err := registry.DeleteKey(registry.CURRENT_USER, name); err != nil {
			t.Errorf("remove temporary uninstall entry: %v", err)
		}
	})

	dir := filepath.Join(t.TempDir(), "工具 测试", "custom location")
	want := filepath.Join(dir, "DeepSeek Harness.exe")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(want, []byte("fixture only"), 0600); err != nil {
		t.Fatal(err)
	}
	set := func(field, value string) {
		t.Helper()
		if err := key.SetStringValue(field, value); err != nil {
			t.Fatal(err)
		}
	}
	check := func(count int) {
		t.Helper()
		got := 0
		for _, path := range dshRegistryPaths() {
			if strings.EqualFold(path, want) {
				got++
			}
		}
		if got != count {
			t.Fatalf("registry discovery matched temporary directory %d times, want %d", got, count)
		}
	}
	set("DisplayName", "DeepSeek Harness Plugin")
	set("InstallLocation", dir)
	check(0)
	set("DisplayName", "DeepSeek Harness")
	check(1)
	report := inspectDSH([]dshCandidate{{want, "Windows 安装记录"}}, bundledDSHTrusted)
	if report.Path != want || report.usable() {
		t.Fatal("incomplete offline fixture misclassified", report)
	}
	set("DisplayIcon", `"`+want+`",0`)
	check(1)
	set("InstallLocation", "")
	check(1)
}
