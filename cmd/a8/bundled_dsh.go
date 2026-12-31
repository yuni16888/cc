package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tidwall/gjson"
)

// DeepSeek-Harness tag dsh-v0.4.0-rc.2, apps/desktop/cli/dsh.cmd.
// Pin the wrapper's normalized bytes as a layout/version check. Never execute
// the wrapper or accept arguments from it. Its launcher is Electron, not Node.
const bundledDSHScript = "dsh/node_modules/@deepseek-ai/dsh-desktop-host/lib/cli.js"
const bundledDSHWrapperHash = "5f017fef14b7b311414ecaffe272714ab470f9dabc9720687b5e676fcd5115b8"

func bundledDSHAt(root string, trusted func(string) bool) (string, string) {
	if !filepath.IsAbs(root) || len(filepath.VolumeName(root)) > 2 {
		return "", ""
	}
	root = filepath.Clean(root)
	exe := filepath.Join(root, "DeepSeek Harness.exe")
	wrapper := filepath.Join(root, "resources/runtime/cli/bin/dsh.cmd")
	archive := filepath.Join(root, "resources/app.asar")
	// Reject redirected files and directories within this per-user install.
	for _, path := range []string{exe, wrapper, archive} {
		for p := path; ; p = filepath.Dir(p) {
			info, err := os.Lstat(p)
			if err != nil || info.Mode()&os.ModeSymlink != 0 ||
				(p == path && (!info.Mode().IsRegular() || info.Size() == 0 || (p == wrapper && info.Size() > 1024))) ||
				(p != path && !info.IsDir()) {
				return "", ""
			}
			if p == root {
				break
			}
		}
	}
	data, err := os.ReadFile(wrapper)
	if err != nil || fmt.Sprintf("%x", sha256.Sum256(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")))) != bundledDSHWrapperHash || !trusted(exe) || !bundledDSHArchive(archive) {
		return "", ""
	}
	return exe, filepath.Join(archive, bundledDSHScript)
}

// The official JS entry is a virtual file inside Electron's ASAR, not a
// filesystem path that os.Stat can resolve. See electron/asar src/disk.ts,
// readArchiveHeaderSync. Bound the header and validate the entry's data range.
func bundledDSHArchive(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	var prefix [4]uint32
	if err != nil || binary.Read(f, binary.LittleEndian, &prefix) != nil {
		return false
	}
	size, n := int64(prefix[1]), int64(prefix[3])
	if prefix[0] != 4 || size > 128<<20 || size != int64(prefix[2])+4 || size != 8+(n+3)/4*4 || n == 0 || size+8 >= info.Size() {
		return false
	}
	header := make([]byte, n)
	if _, err = io.ReadFull(f, header); err != nil || !json.Valid(header) {
		return false
	}
	key := "files." + strings.ReplaceAll(strings.ReplaceAll(bundledDSHScript, ".", "\\."), "/", ".files.")
	entry := gjson.GetBytes(header, key)
	offset, length := entry.Get("offset"), entry.Get("size")
	if offset.Type != gjson.String || length.Type != gjson.Number || entry.Get("unpacked").Bool() || entry.Get("link").Exists() {
		return false
	}
	available := info.Size() - size - 8
	return offset.Int() >= 0 && fmt.Sprint(offset.Int()) == offset.Str && length.Int() > 0 && length.Int() <= available-offset.Int()
}
