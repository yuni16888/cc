package main

import "testing"

func TestChatGPTRegistration(t *testing.T) {
	for _, test := range []struct {
		code  uintptr
		count uint32
		want  string
	}{
		{122, 1, "installed"},
		{122, 3, "installed"},
		{0, 1, "installed"},
		{0, 0, "missing"},
		{122, 0, "unknown"},
		{5, 1, "unknown"},   // access denied even if count was populated
		{120, 0, "unknown"}, // API not implemented
	} {
		if got := chatGPTRegistration(test.code, test.count); got != test.want {
			t.Errorf("code %d count %d: got %q, want %q", test.code, test.count, got, test.want)
		}
	}
}

func TestDetectChatGPT(t *testing.T) {
	status := detectChatGPT()
	switch status {
	case "installed", "missing", "unknown":
		t.Logf("ChatGPT Store registration: %s", status)
	default:
		t.Fatalf("unexpected status %q", status)
	}
}

func TestChatGPTStoreFamilies(t *testing.T) {
	for _, test := range []struct{ current, classic, want string }{
		{"installed", "missing", "installed"},
		{"missing", "installed", "installed"},
		{"unknown", "installed", "installed"},
		{"unknown", "missing", "unknown"},
		{"missing", "unknown", "unknown"},
		{"missing", "missing", "missing"},
	} {
		got := detectChatGPTFamilies(func(name string) string {
			switch name {
			case "OpenAI.Codex_2p2nqsd0c76g0":
				return test.current
			case "OpenAI.ChatGPT-Desktop_2p2nqsd0c76g0":
				return test.classic
			default:
				t.Fatalf("unexpected family %q", name)
				return ""
			}
		})
		if got != test.want {
			t.Errorf("current %q classic %q: got %q, want %q", test.current, test.classic, got, test.want)
		}
	}
}
