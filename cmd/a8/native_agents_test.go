package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/chenhg5/cc-connect/internal/a8"
)

func TestA8LocalAgentNode(t *testing.T) {
	for _, tc := range []struct{ agent, command, script string }{
		{"gemini", "gemini", "@google/gemini-cli/bundle/gemini.js"},
		{"qoder", "qodercli", "@qoder-ai/qodercli/bundle/qodercli.js"},
		{"iflow", "iflow", "@iflow-ai/iflow-cli/bundle/entry.js"},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			d := isolatedCLI(t)
			p := a8.Profile{Agent: tc.agent, Auth: "existing"}
			dir := os.Getenv("PATH")
			cliFixture(t, filepath.Join(dir, tc.command+".cmd"), []byte("not an executable"))
			cliFixture(t, filepath.Join(dir, "node_modules", "other", "bundle", filepath.Base(tc.script)), []byte("unrelated package"))
			node := cliFixture(t, filepath.Join(dir, "node.exe"), []byte("fixture"))
			if _, err := d.resolve(p); err == nil {
				t.Fatal("accepted shim or unrelated script")
			}
			want := cliFixture(t, filepath.Join(dir, "node_modules", tc.script), []byte("fixture"))
			got, err := d.resolve(p)
			if err != nil || got != node {
				t.Fatalf("Node lookup %q %v", got, err)
			}
			if args := d.launchPrefix(p, got); len(args) != 1 || args[0] != want {
				t.Fatalf("unexpected fixed entry %v", args)
			}
			exe := cliFixture(t, filepath.Join(dir, tc.command+".exe"), []byte("fixture"))
			got, err = d.resolve(p)
			if err != nil || got != exe || len(d.launchPrefix(p, got)) != 0 {
				t.Fatalf("lost direct executable priority %q %v", got, err)
			}
		})
	}
}

func TestA8LocalAgentGeminiStandard(t *testing.T) {
	d := isolatedCLI(t)
	node := cliFixture(t, filepath.Join(os.Getenv("ProgramFiles"), "nodejs", "node.exe"), []byte("fixture"))
	entry := cliFixture(t, filepath.Join(os.Getenv("APPDATA"), "npm/node_modules/@google/gemini-cli/bundle/gemini.js"), []byte("fixture"))
	p := a8.Profile{Agent: "gemini", Auth: "existing"}
	got, err := d.resolve(p)
	if err != nil || got != node {
		t.Fatalf("missing Gemini Node fallback: %q %v", got, err)
	}
	if args := d.launchPrefix(p, got); len(args) != 1 || args[0] != entry {
		t.Fatalf("wrong Gemini entry: %v", args)
	}
}

func TestA8LocalAgentCopilot(t *testing.T) {
	for _, parent := range []string{"@github/copilot/node_modules", ""} {
		d := isolatedCLI(t)
		base := os.Getenv("NPM_CONFIG_PREFIX")
		cliFixture(t, filepath.Join(base, "copilot.cmd"), []byte("invalid"))
		cliFixture(t, filepath.Join(base, "node_modules/@github/copilot/npm-loader.js"), []byte("invalid"))
		cliFixture(t, filepath.Join(os.Getenv("PATH"), "node.exe"), []byte("fixture"))
		p := a8.Profile{Agent: "copilot", Auth: "existing"}
		if _, err := d.resolve(p); err == nil {
			t.Fatal("accepted wrapper without platform binary")
		}
		want := cliFixture(t, filepath.Join(base, "node_modules", parent, "@github/copilot-win32-x64/copilot.exe"), []byte("fixture"))
		got, err := d.resolve(p)
		if err != nil || got != want || len(d.launchPrefix(p, got)) != 0 {
			t.Fatalf("unexpected Copilot lookup %q %v", got, err)
		}
	}
}
