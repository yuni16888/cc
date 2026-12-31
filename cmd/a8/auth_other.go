//go:build !windows

package main

func startOfficialLogin(string, string, []string, func()) error { return unsupported }
