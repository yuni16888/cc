package main

import (
	"path/filepath"

	"golang.org/x/sys/windows"
)

func nativeLocal(name string) bool {
	volume := filepath.VolumeName(name)
	if len(volume) != 2 || volume[1] != ':' {
		return false
	}
	root, err := windows.UTF16PtrFromString(volume + "\\")
	return err == nil && windows.GetDriveType(root) == windows.DRIVE_FIXED
}
