package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// A GUI launcher has no terminal. Let Windows allocate the standard console
// handles for the CLI rather than giving it the launcher's null input.
func startOfficialLogin(path, dir string, args []string, done func()) error {
	failed := errors.New("无法打开官方登录窗口，请检查程序安装与 Windows 桌面权限")
	app, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return failed
	}
	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(append([]string{path}, args...)))
	if err != nil {
		return failed
	}
	cwd, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return failed
	}
	var si windows.StartupInfo
	si.Cb = uint32(unsafe.Sizeof(si))
	var pi windows.ProcessInformation
	if windows.CreateProcess(app, line, nil, nil, false, windows.CREATE_NEW_CONSOLE, nil, cwd, &si, &pi) != nil {
		return failed
	}
	windows.CloseHandle(pi.Thread)
	go func() {
		defer done()
		defer windows.CloseHandle(pi.Process)
		windows.WaitForSingleObject(pi.Process, windows.INFINITE)
	}()
	return nil
}
