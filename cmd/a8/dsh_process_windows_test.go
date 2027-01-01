package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This is a second copy of the current Go test executable. Never open the
// user's real desktop client or issue any agent commands.
func TestDSHProcessDiscovery(t *testing.T) {
	if os.Getenv("A8_DSH_PROCESS_FIXTURE") == "1" {
		time.Sleep(25 * time.Second)
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(t.TempDir(), dshDesktopName)
	if err = os.WriteFile(exe, b, 0700); err != nil {
		t.Fatal(err)
	}
	found := func() bool {
		for _, path := range dshProcessPaths() {
			if strings.EqualFold(path, exe) {
				return true
			}
		}
		return false
	}
	if found() {
		t.Fatal("not running")
	}
	cmd := exec.Command(exe, "-test.run=^TestDSHProcessDiscovery$")
	cmd.Env = append(os.Environ(), "A8_DSH_PROCESS_FIXTURE=1")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	for i := 0; i < 40; i++ {
		if found() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("running fixture not discovered")
}
