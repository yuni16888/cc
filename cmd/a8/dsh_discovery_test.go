package main

import (
	"bytes"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHLocation(t *testing.T) {
	root := filepath.Join(t.TempDir(), "自定义 目录", "dev tools")
	exe := filepath.Join(root, dshDesktopName)
	bin := filepath.Join(root, "resources", "runtime", "cli", "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(exe, []byte("no valid component"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	var paths []dshCandidate
	for _, p := range dshPathCandidates() {
		paths = append(paths, dshCandidate{p, "PATH"})
	}
	result := inspectDSH(paths, func(string) bool { return true })
	if result.Path != exe || result.Source != "PATH" || result.usable() || result.Issue == "" {
		t.Fatalf("bad report: %+v", result)
	}
	if r := inspectDSH([]dshCandidate{{"DeepSeek Harness.exe", "relative"}, {filepath.Join(root, "unrelated.exe"), "other"}}, nil); r.Path != "" {
		t.Fatalf("unexpected %+v", r)
	}
}

func TestDSHTicket(t *testing.T) {
	var s dshSelection
	first := s.set(dshReport{Path: "first"})
	again := s.set(dshReport{Path: "first"})
	if first.Ticket == "" || again.Ticket != first.Ticket {
		t.Fatal("unstable selection")
	}
	if p, e := s.selected(first.Ticket); e != nil || p != "first" {
		t.Fatal("lost selection")
	}
	second := s.set(dshReport{Path: "second"})
	if _, e := s.selected(first.Ticket); e == nil {
		t.Fatal("stale path accepted")
	}
	s.set(dshReport{Path: "second", Issue: "invalid"})
	if _, e := s.selected(second.Ticket); e == nil {
		t.Fatal("invalid path accepted")
	}
	d := &desktop{}
	handler := d.panel("127.0.0.1", "secret")
	for _, action := range []string{"save", "version", "authStatus"} {
		r := httptest.NewRequest("POST", "http://127.0.0.1/api", bytes.NewBufferString(`{"Action":"`+action+`","DSHTicket":"arbitrary","P":{"Agent":"dsh","UseDesktop":true,"DSHDesktopPath":"arbitrary"}}`))
		r.Header.Set("Origin", "http://127.0.0.1")
		r.Header.Set("X-A8", "secret")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if !strings.Contains(w.Body.String(), "重新检测") {
			t.Fatal(action, w.Body.String())
		}
	}
}
