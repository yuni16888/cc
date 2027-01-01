package main

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func dshTestLink(target string, wide bool) []byte {
	le := binary.LittleEndian
	header := make([]byte, 80)
	header[0], header[4], header[5], header[6], header[12], header[19] = 76, 1, 20, 2, 192, 70
	header[20] = 3 // HasLinkTargetIDList and HasLinkInfo
	header[76] = 2 // Terminal ID only
	info := make([]byte, 28)
	if wide {
		info = make([]byte, 36)
	}
	info[4] = byte(len(info))
	info[8] = 1
	info[12] = byte(len(info))
	info = append(info, 17, 0, 0, 0, 3, 0, 0, 0, 0, 0, 0, 0, 16, 0, 0, 0, 0)
	info[16] = byte(len(info))
	info = append(info, []byte(target)...)
	info = append(info, 0)
	info[24] = byte(len(info))
	info = append(info, 0)
	if wide {
		le.PutUint32(info[28:], uint32(len(info)))
		for _, c := range utf16.Encode([]rune(target + "\x00")) {
			info = le.AppendUint16(info, c)
		}
		le.PutUint32(info[32:], uint32(len(info)))
		info = append(info, 0, 0)
	}
	le.PutUint32(info, uint32(len(info)))
	return append(header, info...)
}

func TestDSHShortcutTarget(t *testing.T) {
	read := func(data []byte) string { return dshLinkTarget(data, func(s []byte) string { return string(s) }) }
	for _, tc := range []struct {
		target string
		wide   bool
	}{
		{`D:\Apps\DeepSeek Harness.exe`, false},
		{`C:\用户\深度求索\DeepSeek Harness.exe`, true},
	} {
		b := dshTestLink(tc.target, tc.wide)
		if got := read(b); got != tc.target {
			t.Fatalf("target %q, want %q", got, tc.target)
		}
		for i := range b {
			if read(b[:i]) != "" {
				t.Fatal("accepted truncated link")
			}
		}
		b[88] = 3
		if read(b) != "" {
			t.Fatal("accepted network metadata")
		}
		b[88] = 1
		b[77] = 255
		if read(b) != "" {
			t.Fatal("accepted invalid ID list")
		}
	}
	for _, name := range []string{`\\host\share\DeepSeek Harness.exe`, `..\DeepSeek Harness.exe`, `C:\Users\test\dsh.cmd`, `C:\DeepSeek Harness.exe /run`, `C:\x:\DeepSeek Harness.exe`} {
		if read(dshTestLink(name, true)) != "" {
			t.Fatalf("accepted %q", name)
		}
	}
}
