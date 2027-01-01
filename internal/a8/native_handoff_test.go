package a8_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"
)

const (
	nativeDesktopPrompt = "desktop-resume-proof"
	nativeDesktopReply  = "desktop-only-result"
)

// Two Telegram turns surround a separate local Codex CLI turn. This verifies
// the actual on-disk resume path, without requiring or simulating a desktop UI.
func TestA8TelegramCodexHandoff(t *testing.T) {
	if os.Getenv("A8_TEST_TELEGRAM_CLI") != "1" {
		t.Skip("requires Linux Codex CLI and A8_TEST_TELEGRAM_CLI=1")
	}
	checkTelegramAgent(t, "ccswitch-handoff")
}

func runNativeDesktopTurn(t *testing.T, bin, dir, thread string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "exec", "resume", "--skip-git-repo-check", "--json", thread, nativeDesktopPrompt)
	cmd.Dir = dir
	cmd.WaitDelay = time.Second
	output, err := cmd.Output()
	if err != nil {
		t.Fatalf("independent Codex resume failed: %v", err)
	}
	var resumed, answered, completed bool
	for _, line := range bytes.Split(bytes.TrimSpace(output), []byte("\n")) {
		var event struct {
			Type     string
			ThreadID string `json:"thread_id"`
			Item     struct{ Type, Text string }
		}
		if err := json.Unmarshal(line, &event); err != nil {
			t.Fatal(err)
		}
		switch event.Type {
		case "thread.started":
			resumed = event.ThreadID == thread
		case "item.completed":
			answered = answered || (event.Item.Type == "agent_message" && event.Item.Text == nativeDesktopReply)
		case "turn.completed":
			completed = true
		}
	}
	if !resumed || !answered || !completed {
		t.Fatalf("desktop Codex resumed=%t answered=%t completed=%t", resumed, answered, completed)
	}
	t.Logf("independent local Codex PID %d resumed %s and exited", cmd.Process.Pid, thread)
}
