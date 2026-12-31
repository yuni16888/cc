package main

import (
	"bytes"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestA8LocalVaultWindows(t *testing.T) {
	d, p := qaDesktop(t)
	h := nonce(16)
	for _, q := range []request{{Action: "localSave", APIID: "123", APIHash: h}, {Action: "grantFull", ProfileID: p.ID}} {
		if _, err := d.action(q, &pairing{}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(filepath.Join(d.root, "settings.dpapi"))
	if err != nil || bytes.Contains(b, []byte(h)) {
		t.Fatal("cleartext detected")
	}
	d.data = vault{}
	if err = d.load(); err != nil || d.data.Local.Hash != h || d.data.FullProfile != p.ID || d.data.Local.Enabled {
		t.Fatal("vault reload")
	}
	for _, q := range []request{{Action: "revokeFull", ProfileID: p.ID}, {Action: "localForget"}} {
		if _, err = d.action(q, &pairing{}); err != nil {
			t.Fatal(err)
		}
	}
	if d.data.Local.Hash != "" || d.data.FullProfile != "" {
		t.Fatal("revocation failed")
	}
}
func TestA8LocalProcessWindows(t *testing.T) {
	path := os.Getenv("A8_TEST_COMPONENT")
	if path == "" {
		t.Skip("provide pinned local component zip")
	}
	d, _ := qaDesktop(t)
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = d.unpackComponent(f); err != nil {
		t.Fatal(err)
	}
	d.Lock()
	defer d.Unlock()
	d.data.Local = localSettings{ID: "123", Hash: nonce(16)}
	if err = d.ensureLocal(); err != nil {
		t.Fatal(err)
	}
	addr := strings.TrimPrefix(d.local.url, "http://")
	d.stop()
	if c, err := net.DialTimeout("tcp4", addr, time.Second); err == nil {
		c.Close()
		t.Fatal("server still active")
	}
}
