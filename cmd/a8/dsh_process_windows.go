package main

import (
	"golang.org/x/sys/windows"
	"strings"
	"unsafe"
)

func dshProcessPaths() []string {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.CloseHandle(snapshot) }()
	var paths []string
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for e := windows.Process32First(snapshot, &entry); e == nil; e = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), dshDesktopName) {
			continue
		}
		handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if err != nil {
			continue
		}
		var buf [32768]uint16
		n := uint32(len(buf))
		err = windows.QueryFullProcessImageName(handle, 0, &buf[0], &n)
		_ = windows.CloseHandle(handle)
		if err == nil && n > 0 && n <= uint32(len(buf)) {
			paths = append(paths, windows.UTF16ToString(buf[:n]))
		}
	}
	return paths
}
