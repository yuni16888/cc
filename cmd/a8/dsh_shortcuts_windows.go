package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// These are discovery hints. Callers must still verify the signature, wrapper
// and archive using checkDSHBundle before accepting a component.
func dshShortcutPaths() []string {
	var dirs []string
	for _, id := range []*windows.KNOWNFOLDERID{
		windows.FOLDERID_Programs, windows.FOLDERID_CommonPrograms,
		windows.FOLDERID_Desktop, windows.FOLDERID_PublicDesktop,
		windows.FOLDERID_StartMenu, windows.FOLDERID_CommonStartMenu,
	} {
		if dir, err := windows.KnownFolderPath(id, windows.KF_FLAG_DONT_VERIFY); err == nil {
			dirs = append(dirs, dir)
		}
	}
	return dshScanLinks(dirs)
}

func dshScanLinks(dirs []string) []string {
	var targets []string
	roots := len(dirs)
	seen := map[string]bool{}
	left := 24
	for i := 0; i < len(dirs) && left > 0; i++ {
		dir := dirs[i]
		if !dshShortcutLocal(dir, true) {
			continue
		}
		f, err := os.Open(dir)
		if err != nil {
			continue
		}
		entries, _ := f.Readdirnames(256)
		_ = f.Close()
		for _, name := range entries {
			if left == 0 {
				break
			}
			n := strings.ToLower(name)
			if !strings.Contains(n, "deepseek") {
				continue
			}
			path := filepath.Join(dir, name)
			if !strings.HasSuffix(n, ".lnk") {
				if i < roots && len(dirs) < roots+8 {
					dirs = append(dirs, path)
				}
				continue
			}
			left--
			target := dshReadLink(path)
			key := strings.ToLower(target)
			if target != "" && !seen[key] && dshShortcutLocal(target, false) {
				targets = append(targets, target)
				seen[key] = true
			}
		}
	}
	return targets
}

// Check each ancestor before descending. Avoid UNC, mapped drives, junctions,
// cloud placeholders, device names and alternate data streams.
func dshShortcutLocal(path string, directory bool) bool {
	if len(path) < 4 || len(path) > 4096 || strings.Count(path, "\\") > 64 {
		return false
	}
	if !filepath.IsAbs(path) || !nativeLocal(path) || filepath.Clean(path) != path || !filepath.IsLocal(path[3:]) {
		return false
	}
	const skip = windows.FILE_ATTRIBUTE_REPARSE_POINT | windows.FILE_ATTRIBUTE_OFFLINE |
		windows.FILE_ATTRIBUTE_RECALL_ON_OPEN | windows.FILE_ATTRIBUTE_RECALL_ON_DATA_ACCESS
	current := path[:3]
	for _, part := range strings.Split(path[3:], "\\") {
		if strings.Contains(part, ":") || strings.TrimRight(part, ". ") != part {
			return false
		}
		current = filepath.Join(current, part)
		name, err := windows.UTF16PtrFromString(current)
		if err != nil {
			return false
		}
		attr, err := windows.GetFileAttributes(name)
		if err != nil || attr&skip != 0 || (attr&windows.FILE_ATTRIBUTE_DIRECTORY != 0) != (current != path || directory) {
			return false
		}
	}
	return true
}

func dshReadLink(path string) string {
	if !dshShortcutLocal(path, false) {
		return ""
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return ""
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return ""
	}
	f := os.NewFile(uintptr(h), path)
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, 64<<10))
	if err != nil {
		return ""
	}
	return dshLinkTarget(b, func(s []byte) string {
		buf := make([]uint16, len(s))
		n, err := windows.MultiByteToWideChar(0, 8, &s[0], int32(len(s)), &buf[0], int32(len(buf)))
		if err != nil || n <= 0 {
			return ""
		}
		return windows.UTF16ToString(buf[:n])
	})
}
