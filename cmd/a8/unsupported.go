//go:build !windows

// This build supports tests only. There is deliberately no plaintext vault.
package main

import (
	"errors"
	"os"
	"os/exec"
)

var unsupported = errors.New("需要 Windows")

func protect([]byte) ([]byte, error)              { return nil, unsupported }
func unprotect([]byte) ([]byte, error)            { return nil, unsupported }
func hidden(*exec.Cmd)                            {}
func chooseFolder() (string, error)               { return "", unsupported }
func autoStart(bool) error                        { return unsupported }
func main()                                       {}
func ownLocalProcess(*os.Process) (func(), error) { return nil, unsupported }
