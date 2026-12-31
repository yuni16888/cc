package main

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

var desktopPackages = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackagesByPackageFamily")

func detectChatGPT() string {
	return detectChatGPTFamilies(desktopFamilyStatus)
}

func desktopFamilyStatus(name string) string {
	if err := desktopPackages.Find(); err != nil {
		return "unknown"
	}
	family, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return "unknown"
	}
	// The size query alone gives the current user's registration count.
	// No file access, app launch, login probe or package enumeration needed.
	var count, length uint32
	code, _, _ := desktopPackages.Call(
		uintptr(unsafe.Pointer(family)), uintptr(unsafe.Pointer(&count)), 0,
		uintptr(unsafe.Pointer(&length)), 0,
	)
	return chatGPTRegistration(code, count)
}

func detectDesktopApps() map[string]string {
	local, _ := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DONT_VERIFY)
	programs, _ := windows.KnownFolderPath(windows.FOLDERID_UserProgramFiles, windows.KF_FLAG_DONT_VERIFY)
	if programs == "" && local != "" {
		programs = filepath.Join(local, "Programs")
	}
	return inspectDesktopApps(local, programs, desktopFamilyStatus)
}
