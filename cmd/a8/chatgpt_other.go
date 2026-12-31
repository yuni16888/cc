//go:build !windows

package main

func detectChatGPT() string { return "unknown" }

func detectDesktopApps() map[string]string {
	return inspectDesktopApps("", "", func(string) string { return "unknown" })
}
func bundledCodex() string { return "" }
