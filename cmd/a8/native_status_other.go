//go:build !windows

package main

import "strings"

func nativeLocal(name string) bool {
	return !strings.HasPrefix(name, "//")
}
