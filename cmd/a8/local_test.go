package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/chenhg5/cc-connect/internal/a8"
)

func TestA8LocalAuthorization(t *testing.T) {
	d, p := qaDesktop(t)
	if !d.canGrant(p) || d.localStatus()["granted"] != false {
		t.Fatal("unsafe default")
	}
	bad := []request{
		{Action: "localSave", APIID: "-1", APIHash: nonce(16)},
		{Action: "localSave", APIID: "1", APIHash: "123"},
		{Action: "localOn"},
		{Action: "grantFull", ProfileID: "other"},
	}
	for _, q := range bad {
		if _, err := d.action(q, &pairing{}); err == nil {
			t.Fatal(q.Action)
		}
	}
	p.Channels = []a8.Channel{{Enabled: true, Type: "weixin"}}
	if d.canGrant(p) {
		t.Fatal("multiple channels allowed")
	}
	p.Channels = nil
	p.Agent = "opencode"
	if d.canGrant(p) {
		t.Fatal("incompatible agent allowed")
	}
	d.data.Local = localSettings{ID: "16253547", Hash: nonce(16)}
	state, err := d.action(request{Action: "state"}, &pairing{})
	b, _ := json.Marshal(state)
	if err != nil || !d.data.Local.valid() || strings.Contains(string(b), d.data.Local.Hash) || strings.Contains(string(b), d.data.Local.ID) {
		t.Fatal("secret in state")
	}
	if !overlaps(d.root, filepath.Join(d.root, "cache")) || overlaps(d.root, p.Dir) {
		t.Fatal("cache isolation")
	}
	if err = d.unpackComponent(strings.NewReader("bad input")); err == nil || d.hasComponent() {
		t.Fatal("component not validated")
	}
}
func TestA8LocalBotIdentity(t *testing.T) {
	d, _ := qaDesktop(t)
	var wrong bool
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bot" + d.data.Token + "/getMe":
			if wrong {
				w.Write([]byte(`{"ok":true,"result":{"id":42,"is_bot":true}}`))
				return
			}
			w.Write([]byte(`{"ok":true,"result":{"id":12345678,"is_bot":true}}`))
		case "/bot" + d.data.Token + "/logOut":
			w.Write([]byte(`{"ok":true,"result":true}`))
		default:
			http.Redirect(w, r, "/bot"+d.data.Token+"/getMe", 302)
		}
	}))
	defer s.Close()
	if !localBot(s.URL, d.data.Token, "getMe") || !localBot(s.URL, d.data.Token, "logOut") || localBot(s.URL, d.data.Token, "redirect") {
		t.Fatal("unexpected local identity")
	}
	wrong = true
	if localBot(s.URL, d.data.Token, "getMe") {
		t.Fatal("wrong bot accepted")
	}
}
func TestA8LocalComponent(t *testing.T) {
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
	if !d.hasComponent() || verifyComponent(d.componentDir()) != nil {
		t.Fatal("installation failed")
	}
	if err = os.WriteFile(filepath.Join(d.componentDir(), "z.dll"), []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	if verifyComponent(d.componentDir()) == nil {
		t.Fatal("changed DLL accepted")
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	if err := d.unpackComponent(f); err != nil || verifyComponent(d.componentDir()) != nil {
		t.Fatal("repair", err)
	}
}
