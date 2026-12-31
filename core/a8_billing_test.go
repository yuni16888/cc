package core

import (
	"strings"
	"testing"
)

func TestA8Pricing(t *testing.T) {
	p := A8Pricing{"alpha", 1, 5, 0.01}
	if s := p.describe(Event{InputTokens: 5000, OutputTokens: 1000, CacheReadInputTokens: 5000}); !strings.Contains(s, "¥0.010000 · 已达单轮提醒金额") {
		t.Fatal(s)
	}
	if s := p.describe(Event{InputTokens: 5000}); strings.Contains(s, "¥") {
		t.Fatal(s)
	}
	if s := p.describe(Event{}); s != "" {
		t.Fatal(s)
	}
}
