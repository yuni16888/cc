//go:build a8_fulltest

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/chenhg5/cc-connect/core"
)

// Test the actual plugin imports, without attempting to log in to any service.
var a8Platforms = strings.Fields("cloud_web dingtalk discord feishu googlechat lark line matrix max qq qqbot slack telegram tuitui webex wecom weibo weixin wps-agentspace wps-xiezuo yuanbao")

func TestA8FullRegistry(t *testing.T) {
	agents := strings.Fields("acp antigravity claudecode codex copilot cursor devin gemini iflow kimi opencode pi qoder reasonix tmux")
	for _, tc := range []struct {
		name      string
		want, got []string
	}{
		{"agents", agents, core.ListRegisteredAgents()},
		{"platforms", a8Platforms, core.ListRegisteredPlatforms()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			slices.Sort(tc.got)
			t.Logf("%d registered: %v", len(tc.got), tc.got)
			for _, name := range tc.want {
				if !slices.Contains(tc.got, name) {
					t.Errorf("missing %s plugin %q", tc.name, name)
				}
			}
		})
	}
}

func TestA8PlatformExamples(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "a8-platforms.md"))
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile("(?ms)^### [^\\n]*?\\x60([a-z_-]+)\\x60[^\\n]*\\n.*?\\x60{3}json\\n(.*?)\\n\\x60{3}")
	seen := map[string]bool{}
	for _, m := range re.FindAllStringSubmatch(strings.ReplaceAll(string(b), "\r\n", "\n"), -1) {
		name := m[1]
		if !slices.Contains(a8Platforms, name) {
			t.Errorf("undocumented plugin type %q", name)
		}
		seen[name] = true
		var opts map[string]any
		if err := json.Unmarshal([]byte(m[2]), &opts); err != nil {
			t.Errorf("%s example: %v", name, err)
		}
		if owner, _ := opts["allow_from"].(string); owner == "" || owner == "*" {
			t.Errorf("%s example must use a restricted allowlist", name)
		}
	}
	for _, name := range a8Platforms {
		if !seen[name] {
			t.Errorf("missing options for %q", name)
		}
	}
}
