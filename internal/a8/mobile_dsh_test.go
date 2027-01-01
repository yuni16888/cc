package a8_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
)

func TestA8TelegramDSHSwitch(t *testing.T) {
	if os.Getenv("A8_TEST_DSH") == "" || os.Getenv("A8_TEST_TELEGRAM_CLI") != "1" {
		t.Skip("needs local DSH and Telegram fixture")
	}
	for _, item := range os.Environ() {
		k, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(k, "DSH_") || strings.HasPrefix(k, "DEEPSEEK_") {
			t.Setenv(k, "")
		}
	}
	checkTelegramAgent(t, "dsh-switch")
}

func checkDSMobileRequest(t *testing.T, r *http.Request, n int32, first string) string {
	b, err := io.ReadAll(r.Body)
	if err != nil {
		t.Error(err)
	}
	r.Body = io.NopCloser(bytes.NewReader(b))
	has := func(s string) bool { return bytes.Contains(b, []byte(s)) }
	switch n {
	case 0:
		return first
	case 1:
		if !has(first) || !has("computer-alpha") {
			t.Error("desktop lost phone A")
		}
		return "computer-result"
	case 2:
		if has(first) || has("computer-alpha") || !has("other-beta") {
			t.Error("B included A")
		}
		return "other-result"
	case 3:
		if !has("return-alpha") || !has(first) || !has("computer-result") || has("other-beta") || has("other-result") {
			t.Error("wrong A context after switching")
		}
		return "alpha-final"
	default:
		t.Errorf("unexpected DSH request %d", n)
		return "unexpected"
	}
}

func externalDSMobileTurn(t *testing.T, cfg config.AgentConfig, id string) {
	t.Helper()
	ag, err := core.CreateAgent(cfg.Type, cfg.Options)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ag.Stop() }()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	s, err := ag.StartSession(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	}()
	if s.CurrentSessionID() != id {
		t.Fatal("DS started a different conversation")
	}
	if err := s.Send("mobile-task-proof computer-alpha", "test", nil, nil); err != nil {
		t.Fatal(err)
	}
	for {
		select {
		case ev, ok := <-s.Events():
			if !ok || ev.Type == core.EventError {
				t.Fatal("DS failed", ev.Error)
			}
			if ev.Type == core.EventResult {
				return
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}
