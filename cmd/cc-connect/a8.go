package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/chenhg5/cc-connect/config"
	"github.com/chenhg5/cc-connect/core"
	"github.com/chenhg5/cc-connect/internal/a8"
	"io"
	"os"
)

func attachA8(cfg *config.Config) <-chan struct{} {
	if os.Getenv("A8_WORKER") != "1" {
		return nil
	}
	os.Unsetenv("A8_WORKER")
	r := bufio.NewReader(os.Stdin)
	var x a8.Envelope
	if json.NewDecoder(io.LimitReader(r, 1<<20)).Decode(&x) != nil || x.Apply(cfg) != nil {
		fmt.Fprintln(os.Stderr, "A8 配置校验失败")
		os.Exit(1)
	}
	if !x.Active.Silent && !x.Active.TelegramOff {
		cfg.Projects[0].Platforms[0].Options["a8_welcome"] = x.Active.Label + " · " + core.A8AssistantName(x.Active.Agent)
	}
	var targets []core.A8Profile
	for _, t := range x.Targets {
		targets = append(targets, core.A8Profile{ID: t.ID, Label: t.Label, Dir: t.Dir, Agent: t.Agent})
	}
	// Native adapters own credentials and model selection. Pass the launcher’s
	// approved model IDs separately to the session UI, never as a provider.
	if len(targets) > 0 && targets[0].ID == x.Active.ID && x.Active.Auth != "existing" && (x.Active.Agent == "claudecode" || x.Active.Agent == "dsh" && x.Active.Auth != "official") {
		for _, m := range x.Active.Options() {
			targets[0].Models = append(targets[0].Models, core.ModelOption{Name: m.Model, Alias: m.Alias})
		}
	}
	model, _ := cfg.Projects[0].Agent.Options["model"].(string)
	core.ConfigureA8Pricing(core.A8Pricing{Model: model, Input: x.Active.InputRate, Output: x.Active.OutputRate, Threshold: x.Active.Alert})
	control := x.Control
	core.ConfigureA8Profiles(targets, func(id string) { fmt.Printf("A8:%s:switch:%s\n", control, id) })
	done := make(chan struct{})
	go func() { io.Copy(io.Discard, r); close(done) }()
	return done
}
