package opencode

import (
	"context"
	"github.com/chenhg5/cc-connect/core"
	"os"
	"testing"
)

func TestA8DirectoryFilter(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	info, err := os.Stat(root)
	if err != nil {
		t.Fatal(err)
	}
	if !a8SameDirectory(info, root) {
		t.Error("selected work directory not recognized")
	}
	for _, dir := range []string{"", ".", other, other + "/missing"} {
		if a8SameDirectory(info, dir) {
			t.Errorf("accepted %q", dir)
		}
	}
}

func TestA8ConfiguredModelPriority(t *testing.T) {
	a := &Agent{a8: true, cmd: "unused", activeIdx: 0, providers: []core.ProviderConfig{{Name: "a8", Models: []core.ModelOption{{Name: "a8/local-model"}}}}}
	a.StartInitialModelRefresh()
	if models := a.AvailableModels(context.Background()); len(models) != 1 || models[0].Name != "a8/local-model" {
		t.Fatalf("wrong models %v", models)
	}
}
