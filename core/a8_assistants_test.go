package core

import (
	"fmt"
	"strings"
	"testing"
)

func TestA8AssistantSwitch(t *testing.T) {
	prev, sel, epoch, pending := a8Targets, a8Select, a8ProfileEpoch, a8SwitchPending.Load()
	defer func() { a8Targets, a8Select, a8ProfileEpoch = prev, sel, epoch; a8SwitchPending.Store(pending) }()
	f := pairedA8(t)
	same := t.TempDir()
	profiles := []A8Profile{
		{Dir: same, Agent: "codex", Label: "开发", ID: "0123456789abcdef"},
		{Dir: same, Agent: "dsh", Label: "深度", ID: "ab00000000000001"},
		{Dir: same, Agent: "claudecode", Label: "代码", ID: "ab00000000000002"},
		{Dir: t.TempDir(), Agent: "codex", Label: "其他目录", ID: "ab00000000000003"},
	}
	var selections []string
	setup := func() { ConfigureA8Profiles(profiles, func(id string) { selections = append(selections, id) }) }
	menu := func() string {
		f.send("••• 更多", false)
		f.tap("切换助手")
		if strings.Contains(fmt.Sprint(f.buttonRows), "其他目录") {
			t.Fatal("cross-project assistant")
		}
		f.button("2 · CC · Claude Code / 代码")
		return f.button("1 · DS · DeepSeek Harness / 深度")
	}
	setup()
	cmd := menu()
	f.send(cmd, false)
	setup()
	f.send(cmd, true)
	cmd = menu()
	gen, ok := f.s.TryLock()
	if !ok {
		t.Fatal("session busy")
	}
	f.send(cmd, true)
	f.s.Unlock(gen)
	if len(selections) != 0 {
		t.Fatal("forged, stale or busy switch")
	}
	f.send(cmd, true)
	f.send(cmd, true)
	if len(selections) != 1 || selections[0] != profiles[1].ID {
		t.Fatalf("selections %v", selections)
	}
}
