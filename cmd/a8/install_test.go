package main

import (
	"archive/tar"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestA8NativePath(t *testing.T) {
	for _, name := range []string{"package/../escape", "package/C:/escape", "package/dir\\escape", "package//escape", "wrong/file"} {
		var src bytes.Buffer
		w := tar.NewWriter(&src)
		if err := w.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		w.Close()
		if err := unpackNative(t.TempDir(), &src); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
}
func TestA8NativeDigest(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "bad")
	if err := installNative(dir, nativePackages["codex"], bytes.NewBufferString("bad")); err == nil {
		t.Fatal("accepted bad digest")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("unexpected published dir")
	}
}
func TestA8NativePackage(t *testing.T) {
	path := os.Getenv("A8_TEST_ARCHIVES")
	if path == "" {
		t.Skip("set A8_TEST_ARCHIVES to the folder of the official Codex npm archive and OpenCode Windows ZIP")
	}
	for _, name := range []string{"codex", "opencode"} {
		p := nativePackages[name]
		d := desktop{root: t.TempDir()}
		dir := nativeDir(d.root, name, p)
		in, err := os.Open(filepath.Join(path, filepath.Base(p.archive)))
		if err != nil {
			t.Fatal(err)
		}
		defer in.Close()
		if err = installNative(dir, p, in); err != nil {
			t.Fatal(err)
		}
		exe, err := d.binary(name)
		if err != nil || exe != filepath.Join(dir, p.exe) {
			t.Fatalf("lookup %s: %s %v", name, exe, err)
		}
		t.Logf("%s checksum, extraction and lookup OK", name)
	}
}
