package a8

import (
	"encoding/json"
	"github.com/chenhg5/cc-connect/config"
	"strings"
	"testing"
)

func TestA8AuthRoutes(t *testing.T) {
	for _, agent := range []string{"codex", "opencode"} {
		for _, auth := range []string{"existing", "official", "custom"} {
			p := Profile{ID: "0123456789abcdef", Label: "项目", Dir: t.TempDir(), Agent: agent, Auth: auth, Base: "https://example.invalid/v1", Model: "test", Key: "fixture-only", Protocol: "responses"}
			if agent == "opencode" {
				p.Protocol = "chat"
			}
			if auth == "existing" {
				p.Model = ""
			}
			x := Envelope{Active: p, User: "234", Token: "123456:" + strings.Repeat("b", 30), Control: strings.Repeat("x", 44), Binary: p.Dir + "/cli.exe"}
			c := config.Config{Projects: []config.ProjectConfig{{}}}
			if err := x.Apply(&c); err != nil {
				t.Fatal(err)
			}
			a := c.Projects[0].Agent
			raw, _ := json.Marshal(a)
			if auth == "existing" && (strings.Contains(string(raw), "fixture-only") || strings.Contains(string(raw), "example.invalid") || len(a.Providers) > 0 || a.Options["provider"] != nil) {
				t.Fatal("native auth was overridden")
			}
			if auth == "official" && (!strings.Contains(string(raw), "api.openai.com") || strings.Contains(string(raw), "example.invalid")) {
				t.Fatal("wrong official endpoint")
			}
			if auth == "custom" && !strings.Contains(string(raw), "example.invalid") {
				t.Fatal("missing custom endpoint")
			}
		}
	}
}

func TestA8NativeOpenCodeEnv(t *testing.T) {
	raw := `{"provider":{"local":{"name":"my-local"}},"permission":{"bash":{"*":"ask","rm *":"deny"},"edit":"deny","webfetch":"allow"}}`
	out, err := nativeOpenCodeConfig(raw)
	if err != nil || !strings.Contains(out, "my-local") || !strings.Contains(out, `"edit":"deny"`) || !strings.Contains(out, `"bash":"deny"`) || !strings.Contains(out, `"webfetch":"ask"`) || !strings.Contains(out, `"external_directory":"deny"`) {
		t.Fatal("native configuration regression")
	}
	out, err = nativeOpenCodeConfig(`{"permission":"deny"}`)
	if err != nil || strings.Contains(out, "ask") {
		t.Fatal("global denial lost")
	}
	for _, invalid := range []string{"null", "bad", `{"permission":10}`} {
		if _, err = nativeOpenCodeConfig(invalid); err == nil {
			t.Fatal("invalid content accepted")
		}
	}
}
