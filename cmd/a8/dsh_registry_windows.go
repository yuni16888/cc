package main

import (
	"os"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func init() {
	readDSHRegistry = windowsDSHRegistryPaths
}

func windowsDSHRegistryPaths() []string {
	const base = `SOFTWARE\Microsoft\Windows\CurrentVersion\`
	var paths []string
	seen := make(map[string]bool)
	add := func(path string) {
		if path == "" {
			return
		}
		key := strings.ToLower(path)
		if seen[key] {
			return
		}
		seen[key] = true
		// Even an apparent drive-letter path can be a mapped network drive.
		root, err := windows.UTF16PtrFromString(path[:3])
		if err != nil {
			return
		}
		switch windows.GetDriveType(root) {
		case windows.DRIVE_FIXED, windows.DRIVE_REMOVABLE:
			paths = append(paths, path)
		}
	}
	for _, hive := range []registry.Key{registry.CURRENT_USER, registry.LOCAL_MACHINE} {
		for _, view := range []uint32{registry.WOW64_64KEY, registry.WOW64_32KEY} {
			app, err := registry.OpenKey(hive, base+`App Paths\`+dshRegistryExe, registry.QUERY_VALUE|view)
			if err == nil {
				value, _, _ := app.GetStringValue("")
				_ = app.Close()
				add(dshRegistryPath(value, "App Paths", os.Getenv))
			}
			uninstall, err := registry.OpenKey(hive, base+"Uninstall", registry.ENUMERATE_SUB_KEYS|view)
			if err != nil {
				continue
			}
			// A bounded enumeration can return valid names together with io.EOF.
			names, _ := uninstall.ReadSubKeyNames(4096)
			for _, name := range names {
				key, err := registry.OpenKey(uninstall, name, registry.QUERY_VALUE|view)
				if err != nil {
					continue
				}
				found := dshRegistryUninstall(func(field string) string {
					value, _, _ := key.GetStringValue(field)
					return value
				}, os.Getenv)
				_ = key.Close()
				for _, path := range found {
					add(path)
				}
			}
			_ = uninstall.Close()
		}
	}
	return paths
}
