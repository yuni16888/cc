package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestA8DPAPIRoundTrip(t *testing.T) {
	d, p := qaDesktop(t)
	v := d.data
	if err := d.persist(v); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(d.root, "settings.dpapi"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(p.Key)) || bytes.Contains(raw, []byte(v.Token)) {
		t.Fatal("plaintext detected")
	}
	d.data = vault{}
	if err = d.load(); err != nil || d.data.Token != v.Token || len(d.data.Profiles) != 1 || d.data.Profiles[0].Key != p.Key {
		t.Fatalf("round trip: %v", err)
	}
}
func TestA8OfflineWindowsWorker(t *testing.T) {
	src := os.Getenv("A8_TEST_WORKER")
	if src == "" {
		t.Skip("set A8_TEST_WORKER to an absolute cc-connect.exe path")
	}
	d, _ := qaDesktop(t)
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(d.bin, "cc-connect.exe"), b, 0700); err != nil {
		t.Fatal(err)
	}
	// A placeholder is sufficient here. Do not send an actual task.
	if err = os.WriteFile(filepath.Join(d.bin, "codex.exe"), []byte("placeholder"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("NO_PROXY", "127.0.0.1,localhost")
	for range 2 {
		d.Lock()
		err = d.start()
		d.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(20 * time.Second)
		ok := false
		for time.Now().Before(deadline) {
			time.Sleep(300 * time.Millisecond)
			d.Lock()
			ok = d.proc != nil && d.proc.addr != "" && d.sessions() != nil && d.tasks() != nil
			d.Unlock()
			if ok {
				break
			}
		}
		d.Lock()
		d.stop()
		d.Unlock()
		if !ok {
			t.Fatalf("management unavailable %v", d.logs)
		}
	}
}
