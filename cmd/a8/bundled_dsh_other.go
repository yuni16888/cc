//go:build !windows

package main

func bundledDSHTrusted(string) bool { return false }
func dshProcessPaths() []string     { return nil }
func dshShortcutPaths() []string    { return nil }
