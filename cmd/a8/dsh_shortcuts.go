package main

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
)

// MS-SHLLINK sections 2.1–2.3. Read only a local LinkInfo, never ask the
// Windows shell to resolve a target, expand arguments, run code or find icons.
// The ANSI decoder uses the host code page for older links.
func dshLinkTarget(data []byte, ansi func([]byte) string) string {
	const signature = "L\x00\x00\x00\x01\x14\x02\x00\x00\x00\x00\x00\xc0\x00\x00\x00\x00\x00\x00F"
	le := binary.LittleEndian
	if len(data) < 76 || string(data[:20]) != signature {
		return ""
	}
	flags := le.Uint32(data[20:])
	if flags&2 == 0 || flags&0x100 != 0 { // HasLinkInfo, not ForceNoLinkInfo
		return ""
	}
	b := data[76:]
	if flags&1 != 0 {
		if len(b) < 2 || int(le.Uint16(b))+2 > len(b) {
			return ""
		}
		b = b[int(le.Uint16(b))+2:]
	}
	if len(b) < 28 || le.Uint32(b) > uint32(len(b)) {
		return ""
	}
	header, total := le.Uint32(b[4:]), le.Uint32(b)
	if (header != 28 && header < 36) || header >= total || le.Uint32(b[8:]) != 1 {
		return "" // No local path or includes a network link.
	}
	b = b[:total]
	wide := header >= 36
	read := func(field int) (string, bool) {
		off := le.Uint32(b[field:])
		if off < header || off >= total {
			return "", false
		}
		tail := b[off:]
		if !wide {
			end := bytes.IndexByte(tail, 0)
			if end < 0 {
				return "", false
			}
			if end == 0 {
				return "", true
			}
			value := ansi(tail[:end])
			return value, value != ""
		}
		var units []uint16
		for ; len(tail) >= 2; tail = tail[2:] {
			c := le.Uint16(tail)
			if c == 0 {
				return string(utf16.Decode(units)), true
			}
			units = append(units, c)
		}
		return "", false
	}
	local, suffix := 16, 24
	if wide {
		local, suffix = 28, 32
	}
	base, ok := read(local)
	if !ok || len(base) < 3 || base[1:3] != ":\\" {
		return ""
	}
	end, ok := read(suffix)
	if !ok {
		return ""
	}
	target := base + end
	if !strings.HasSuffix(strings.ToLower(target), "\\deepseek harness.exe") || strings.ContainsAny(target[2:], ":/*?\"<>|") {
		return ""
	}
	return target
}
