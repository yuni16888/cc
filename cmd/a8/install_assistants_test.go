package main

import (
	"encoding/base64"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestA8AssistantLookup(t *testing.T) {
	home := filepath.Join(t.TempDir(), "运行 目录")
	d := desktop{root: home, bin: filepath.Join(home, "application")}
	t.Setenv("PATH", d.bin)
	t.Setenv("APPDATA", filepath.Join(home, "AppData"))
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	create := func(path string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("test"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	claude := filepath.Join(home, ".local", "bin", "claude.exe")
	create(claude)
	if f, err := d.binary("claudecode"); err != nil || f != claude || d.prefix("claudecode", f) != nil {
		t.Fatalf("Claude lookup %q %v", f, err)
	}
	node := filepath.Join(d.bin, "node.exe")
	create(node)
	if _, err := d.binary("dsh"); err == nil {
		t.Fatal("Node alone cannot be DSH")
	}
	entry := filepath.Join(os.Getenv("APPDATA"), "npm", dshScript)
	create(entry)
	if f, err := d.binary("dsh"); err != nil || f != node || d.prefix("dsh", f)[0] != entry {
		t.Fatalf("npm DSH lookup %q %v", f, err)
	}
	exe := filepath.Join(d.bin, "dsh.exe")
	create(exe)
	if f, err := d.binary("dsh"); err != nil || f != exe || d.prefix("dsh", f) != nil {
		t.Fatalf("standalone DSH lookup %q %v", f, err)
	}
	managed := nativeDir(home, "dsh", nativePackages["dsh"])
	node = filepath.Join(managed, "node.exe")
	create(node)
	entry = filepath.Join(managed, dshScript)
	create(entry)
	if f, err := d.binary("dsh"); err != nil || f != node || d.prefix("dsh", f)[0] != entry {
		t.Fatalf("managed DSH lookup %q %v", f, err)
	}
	if err := d.install("dsh"); err != nil {
		t.Fatal(err)
	}
	if err := extractNode(t.TempDir(), strings.NewReader("corrupt")); err != errBadNode {
		t.Fatal("bad node package accepted")
	}
}

func TestA8DSHPins(t *testing.T) {
	var lock struct {
		Packages map[string]struct{ Resolved, Integrity, Version string }
	}
	if err := json.Unmarshal([]byte(dshLock), &lock); err != nil {
		t.Fatal(err)
	}
	p := nativePackages["dsh"]
	mainPkg := lock.Packages["node_modules/@deepseek-ai/dsh"]
	if mainPkg.Version != p.version || mainPkg.Integrity != "sha512-"+p.digest || mainPkg.Resolved != "https://registry.npmjs.org/"+p.archive {
		t.Fatal("DSH version or integrity mismatch")
	}
	for name, dep := range lock.Packages {
		if name == "" {
			continue
		}
		digest, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dep.Integrity, "sha512-"))
		if err != nil || len(digest) != 64 || !strings.HasPrefix(dep.Integrity, "sha512-") || !strings.HasPrefix(dep.Resolved, "https://registry.npmjs.org/") || !strings.HasPrefix(name, "node_modules/") || !filepath.IsLocal(name) {
			t.Fatalf("unexpected dependency source or digest %s", name)
		}
	}
	t.Logf("pinned npm dependencies including optional targets: %d", len(lock.Packages)-1)
}

func TestA8WindowsAssistantArchives(t *testing.T) {
	path := os.Getenv("A8_TEST_ASSISTANT_ARCHIVES")
	if path == "" {
		t.Skip("set A8_TEST_ASSISTANT_ARCHIVES to directory with the pinned Claude tgz and Node zip")
	}
	p := nativePackages["claudecode"]
	d := desktop{root: t.TempDir(), bin: t.TempDir()}
	file, err := os.Open(filepath.Join(path, filepath.Base(p.archive)))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	dir := nativeDir(d.root, "claudecode", p)
	if err = installNative(dir, p, file); err != nil {
		t.Fatal(err)
	}
	if exe, err := d.binary("claudecode"); err != nil || exe != filepath.Join(dir, p.exe) {
		t.Fatal("Claude archive layout mismatch")
	}
	runtime := t.TempDir()
	archive, err := os.Open(filepath.Join(path, dshRuntime+".zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if err = extractNode(runtime, archive); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"node.exe", "LICENSE", "node_modules/npm/bin/npm-cli.js"} {
		if !regularScript(filepath.Join(runtime, name)) {
			t.Fatalf("missing %s", name)
		}
	}
}
