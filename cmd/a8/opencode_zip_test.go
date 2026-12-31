package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestA8OpenCodeReleaseRedirect(t *testing.T) {
	for url, allowed := range map[string]bool{
		"https://release-assets.githubusercontent.com/download":      true,
		"http://release-assets.githubusercontent.com/download":       false,
		"https://other.invalid/download":                             false,
		"https://release-assets.githubusercontent.com:444/download":  false,
		"https://user@release-assets.githubusercontent.com/download": false,
	} {
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		if (openCodeReleaseRedirect(req, nil) == nil) != allowed || openCodeReleaseRedirect(req, make([]*http.Request, 5)) == nil {
			t.Fatalf("unexpected redirect handling: %s", url)
		}
	}
}

func TestA8OpenCodeZIP(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mode  os.FileMode
		count int
		ok    bool
	}{
		{"opencode.exe", 0700, 1, true},
		{"../opencode.exe", 0700, 1, false},
		{"OpenCode Desktop.exe", 0700, 1, false},
		{"opencode.exe", os.ModeSymlink | 0700, 1, false},
		{"opencode.exe", 0700, 2, false},
	} {
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		for i := 0; i < tc.count; i++ {
			h := &zip.FileHeader{Name: tc.name}
			h.SetMode(tc.mode)
			w, err := zw.CreateHeader(h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = w.Write([]byte("fixture")); err != nil {
				t.Fatal(err)
			}
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		root := filepath.Join(t.TempDir(), "stage")
		err := unpackOpenCodeZIP(root, bytes.NewReader(buf.Bytes()), int64(buf.Len()))
		if (err == nil) != tc.ok {
			t.Errorf("%+v: %v", tc, err)
		}
		if tc.ok && !regularScript(filepath.Join(root, "opencode.exe")) {
			t.Fatal("not extracted")
		}
	}
}

func TestA8OpenCodeUpgrade(t *testing.T) {
	d := isolatedCLI(t)
	legacy := cliFixture(t, filepath.Join(d.root, "agents", "opencode-1.19.6", "bin", "opencode.exe"), []byte("fixture"))
	p := nativePackages["opencode"]
	dest := nativeDir(d.root, "opencode", p)
	if err := installNative(dest, p, bytes.NewBufferString("bad")); err == nil {
		t.Fatal("accepted bad ZIP digest")
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("published broken ZIP")
	}
	if got, err := d.binary("opencode"); err != nil || got != legacy {
		t.Fatalf("legacy not preserved: %q %v", got, err)
	}
	current := cliFixture(t, filepath.Join(dest, p.exe), []byte("fixture"))
	if got, err := d.binary("opencode"); err != nil || got != current {
		t.Fatalf("new installation not found: %q %v", got, err)
	}
}
