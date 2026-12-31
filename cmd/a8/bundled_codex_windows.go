package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

var packagePathByName = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackagePathByFullName")

// Query only the official current-user MSIX family. Never search other
// WindowsApps directories, change ACLs or copy a private runtime.
func bundledCodex() string {
	if desktopPackages.Find() != nil || packagePathByName.Find() != nil {
		return ""
	}
	family, _ := windows.UTF16PtrFromString("OpenAI.Codex_2p2nqsd0c76g0")
	var count, length uint32
	code, _, _ := desktopPackages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0, uintptr(unsafe.Pointer(&length)), 0)
	if code != 122 || count == 0 || count > 32 || length < 1 || length > 32768 {
		return ""
	}
	names := make([]*uint16, count)
	buf := make([]uint16, length)
	code, _, _ = desktopPackages.Call(uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), uintptr(unsafe.Pointer(&names[0])), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&buf[0])))
	if code != 0 || count > uint32(len(names)) {
		return ""
	}
	defer runtime.KeepAlive(buf)
	for _, name := range names[:count] {
		if name == nil {
			continue
		}
		full := windows.UTF16PtrToString(name)
		if !strings.HasPrefix(full, "OpenAI.Codex_") || !strings.HasSuffix(full, "__2p2nqsd0c76g0") {
			continue
		}
		path := make([]uint16, 32768)
		size := uint32(len(path))
		code, _, _ = packagePathByName.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&path[0])))
		if code != 0 {
			continue
		}
		root := windows.UTF16ToString(path)
		if filepath.IsAbs(root) && len(filepath.VolumeName(root)) == 2 {
			// This layout is version-dependent. The GUI at app/Codex.exe is never a candidate.
			if p := sidecarFile(filepath.Join(root, "app", "resources", "codex.exe")); p != "" {
				return p
			}
		}
	}
	return ""
}
