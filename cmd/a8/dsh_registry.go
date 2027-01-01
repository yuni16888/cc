package main

import (
	"strconv"
	"strings"
)

const (
	dshRegistryProduct = "DeepSeek Harness"
	dshRegistryExe     = dshRegistryProduct + ".exe"
)

// Installed only by the Windows build. These are untrusted location hints;
// the caller still checks the actual executable and the packaged CLI.
var readDSHRegistry func() []string

func dshRegistryPaths() []string {
	if readDSHRegistry == nil {
		return nil
	}
	return readDSHRegistry()
}

// Interpret only a local absolute path. Never turn a registry command into
// argv or expand arbitrary environment variables supplied by another program.
// Parsing uses Windows separators explicitly so it can also be tested on Linux.
func dshRegistryPath(raw, field string, env func(string) string) string {
	if len(raw) > 32767 || strings.ContainsAny(raw, "\x00\r\n") {
		return ""
	}
	path := strings.TrimSpace(raw)
	if field == "DisplayIcon" {
		// Standard shell icon syntax: "drive:\path\name.exe",0
		if comma := strings.LastIndexByte(path, ','); comma >= 0 {
			if _, err := strconv.ParseInt(strings.TrimSpace(path[comma+1:]), 10, 32); err == nil {
				path = strings.TrimSpace(path[:comma])
			}
		}
	}
	if len(path) >= 2 && path[0] == '"' && path[len(path)-1] == '"' {
		path = path[1 : len(path)-1]
	}
	if strings.HasPrefix(path, "%") {
		key, rest, ok := strings.Cut(path[1:], "%")
		if !ok || !strings.HasPrefix(rest, "\\") && !strings.HasPrefix(rest, "/") {
			return ""
		}
		key = strings.ToUpper(key)
		switch key {
		case "LOCALAPPDATA", "PROGRAMFILES", "PROGRAMFILES(X86)", "PROGRAMW6432", "USERPROFILE", "SYSTEMDRIVE":
			path = env(key) + rest
		default:
			return ""
		}
	}
	path = strings.ReplaceAll(path, "/", "\\")
	if len(path) < 4 || path[0]|0x20 < 'a' || path[0]|0x20 > 'z' || path[1:3] != ":\\" ||
		strings.ContainsAny(path[3:], "\x00\r\n\t:*?\"<>|%") {
		return ""
	}
	if field == "InstallLocation" {
		path = strings.TrimSuffix(path, "\\")
	}
	parts := strings.Split(path[3:], "\\")
	for _, part := range parts {
		if part == "" || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return ""
		}
	}
	switch field {
	case "InstallLocation":
		return path + "\\" + dshRegistryExe
	case "DisplayIcon", "App Paths":
		if strings.EqualFold(parts[len(parts)-1], dshRegistryExe) {
			return path
		}
	case "UninstallString":
		if len(parts) > 1 && strings.EqualFold(parts[len(parts)-1], "Uninstall "+dshRegistryExe) {
			return path[:strings.LastIndexByte(path, '\\')+1] + dshRegistryExe
		}
	}
	return ""
}

// electron-builder-config.mjs sets uninstallDisplayName to productName.
// The NSIS include also sets InstallLocation on the uninstall entry.
func dshRegistryUninstall(get func(string) string, env func(string) string) []string {
	if !strings.EqualFold(strings.TrimSpace(get("DisplayName")), dshRegistryProduct) {
		return nil
	}
	var paths []string
	for _, field := range []string{"InstallLocation", "DisplayIcon", "UninstallString"} {
		if path := dshRegistryPath(get(field), field, env); path != "" {
			paths = append(paths, path)
		}
	}
	return paths
}
